package ready

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/camtordev/bunji/internal/execution/sandbox"
	"github.com/camtordev/bunji/internal/explore"
)

// Cause is why a test user does not enter, as Bunji reads it in the check of the browser, the log of the application
// and the tables (encargo 2).
type Cause string

// Causes of a login that fails.
const (
	CauseNoTables       Cause = "no_tables"
	CauseNoUser         Cause = "no_user"
	CauseBadPassword    Cause = "bad_password"
	CauseRejected       Cause = "rejected" // no user or a bad password, when the tables cannot be read
	CauseUnconfirmed    Cause = "unconfirmed"
	CausePasswordChange Cause = "password_change"
	CauseWrongRole      Cause = "wrong_role"
	CauseOtherPage      Cause = "other_page"
	CauseServerError    Cause = "server_error"
)

// maxGuided bounds the actions that Bunji tries before the agent, each one followed by a check.
const maxGuided = 8

// Tried is one action that Bunji tried for a role, and whether the role entered after it.
type Tried struct {
	Role    string `json:"role"`
	Cause   Cause  `json:"cause"`
	Action  string `json:"action"`
	Entered bool   `json:"entered"`
}

// Database is the database service of the application, for the actions that read or change the row of a user.
type Database struct {
	Component string
	Engine    string
}

var (
	missingTables = regexp.MustCompile(`ER_NO_SUCH_TABLE|Table '[^'\n]+' doesn't exist|relation "[^"\n]+" does not ` +
		`exist|no such table:|Base table or view not found|UndefinedTable`)
	confirmPage  = regexp.MustCompile(`(?i)verif|confirm|activat|pending|inactive|disabled|blocked|locked`)
	passwordPage = regexp.MustCompile(`(?i)password[/_-]*(?:change|expired|reset|update|new)|` +
		`(?:change|expired|reset|update|new)[/_-]*password|first[/_-]*login`)
	// plainText is what goes inside a literal of SQL without escaping anything.
	plainText = regexp.MustCompile(`^[A-Za-z0-9._@+-]+$`)
	// otherPages are the usual login pages of the frameworks.
	otherPages = []string{"/login", "/admin/login/", "/accounts/login/", "/users/sign_in", "/auth/login", "/signin"}
)

// classify reads why the login l failed.
func (s *session) classify(ctx context.Context, l explore.Login) Cause {
	switch {
	case strings.Contains(l.Error, "without the permissions of its role"):
		return CauseWrongRole
	case strings.Contains(l.Error, "no login form"):
		return CauseOtherPage
	case serverError.MatchString(l.Error):
		if missingTables.MatchString(s.appLog(ctx)) {
			return CauseNoTables
		}
		return CauseServerError
	case passwordPage.MatchString(l.URL):
		return CausePasswordChange
	case confirmPage.MatchString(l.URL):
		return CauseUnconfirmed
	case slices.ContainsFunc(s.task.Notes, missingTables.MatchString):
		return CauseNoTables
	}
	switch s.userRows(ctx, l.Login) {
	case 0:
		return CauseNoUser
	case -1:
		return CauseRejected
	}
	return CauseBadPassword
}

func (s *session) appLog(ctx context.Context) string {
	if s.box == nil {
		return ""
	}
	out, err := s.box.Logs(ctx, s.task.App)
	if err != nil {
		return ""
	}
	return out[max(0, len(out)-maxLog):]
}

// userRows counts the rows of the usual tables of users with the login, or -1 when it cannot.
func (s *session) userRows(ctx context.Context, login string) int {
	db := s.task.Database
	if s.box == nil || db == nil || !plainText.MatchString(login) {
		return -1
	}
	total, read := 0, false
	for _, q := range []string{"SELECT COUNT(*) FROM users WHERE email = '%[1]s'",
		"SELECT COUNT(*) FROM auth_user WHERE username = '%[1]s' OR email = '%[1]s'"} {
		out, err := s.box.Exec(ctx, db.Component, nil, "sh", "-c", sqlCommand(db.Engine, fmt.Sprintf(q, login), true))
		n, perr := strconv.Atoi(strings.TrimSpace(lastLine(out)))
		if err == nil && perr == nil {
			total, read = total+n, true
		}
	}
	if !read {
		return -1
	}
	return total
}

// sqlCommand runs one statement with the client of the database of the sandbox, which has its variables.
func sqlCommand(engine, statement string, quiet bool) string {
	if engine == sandbox.EnginePostgres {
		flags := "-v ON_ERROR_STOP=1"
		if quiet {
			flags += " -At"
		}
		return `psql ` + flags + ` -U "$POSTGRES_USER" -d "$POSTGRES_DB" -c "` + statement + `"`
	}
	flags := ""
	if quiet {
		flags = " -N -B"
	}
	return `mysql` + flags + ` -u root -p"$MYSQL_ROOT_PASSWORD" "$MYSQL_DATABASE" -e "` + statement + `"`
}

func lastLine(out string) string {
	lines := strings.Split(strings.TrimSpace(out), "\n")
	return lines[len(lines)-1]
}

// action is one thing that Bunji can do for a cause: a change of the data, a restart or another page.
type action struct {
	id  string
	sql string // a statement on the row of the user, with %[1]s the login and %[2]s the role
	do  func(s *session, ctx context.Context, l explore.Login) bool
}

// rowChanges are the changes of the row of a user for each cause, by the usual names of the frameworks.
var rowChanges = map[Cause][]action{
	CauseUnconfirmed: {
		{id: "email_verified_at", sql: "UPDATE users SET email_verified_at = CURRENT_TIMESTAMP WHERE email = '%[1]s'"},
		{id: "confirmed_at", sql: "UPDATE users SET confirmed_at = CURRENT_TIMESTAMP WHERE email = '%[1]s'"},
		{id: "auth_user.is_active", sql: "UPDATE auth_user SET is_active = TRUE WHERE username = '%[1]s' OR " +
			"email = '%[1]s'"},
		{id: "is_active", sql: "UPDATE users SET is_active = TRUE WHERE email = '%[1]s'"},
		{id: "active", sql: "UPDATE users SET active = TRUE WHERE email = '%[1]s'"},
		{id: "enabled", sql: "UPDATE users SET enabled = TRUE WHERE email = '%[1]s'"},
	},
	CausePasswordChange: {
		{id: "must_change_password", sql: "UPDATE users SET must_change_password = FALSE WHERE email = '%[1]s'"},
		{id: "password_change_required", sql: "UPDATE users SET password_change_required = FALSE WHERE " +
			"email = '%[1]s'"},
		{id: "force_password_change", sql: "UPDATE users SET force_password_change = FALSE WHERE email = '%[1]s'"},
	},
	CauseWrongRole: {
		{id: "auth_user.is_staff", sql: "UPDATE auth_user SET is_staff = TRUE, is_superuser = TRUE WHERE " +
			"username = '%[1]s' OR email = '%[1]s'"},
		{id: "role", sql: "UPDATE users SET role = '%[2]s' WHERE email = '%[1]s'"},
		{id: "is_admin", sql: "UPDATE users SET is_admin = TRUE WHERE email = '%[1]s'"},
	},
}

// actionsFor returns the actions for a cause, in the order in which they are tried.
func actionsFor(c Cause) []action {
	prepare := action{id: "prepare", do: (*session).prepareAgain}
	restart := action{id: "restart", do: (*session).restartApp}
	switch c {
	case CauseNoTables, CauseServerError:
		return []action{restart, prepare}
	case CauseNoUser, CauseBadPassword, CauseRejected:
		return []action{prepare}
	case CauseOtherPage:
		var out []action
		for _, p := range otherPages {
			out = append(out, action{id: "page " + p, do: otherPage(p)})
		}
		return out
	}
	return rowChanges[c]
}
