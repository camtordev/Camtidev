package ready_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/execution/sandbox"
	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/llm"
	"github.com/camtordev/bunji/internal/ready"
	"github.com/camtordev/bunji/internal/seed"
)

// door is the shop of agent_test.go with the reasons why a user does not enter: tables, rows, columns and pages.
type door struct {
	*shop
	tables, broken                  bool
	unconfirmed, mustChange, noRole bool
	page                            string
	executed                        []string
}

func newDoor() *door {
	return &door{shop: &shop{users: map[string]string{}}, tables: true}
}

func (d *door) Exec(ctx context.Context, component string, env map[string]string, command ...string) (string, error) {
	last := command[len(command)-1]
	d.executed = append(d.executed, last)
	switch {
	case strings.Contains(last, "SELECT COUNT(*) FROM users"):
		if strings.Contains(last, "'"+"ana@shop.test"+"'") && d.users["ana@shop.test"] != "" {
			return "1\n", nil
		}
		return "0\n", nil
	case strings.Contains(last, "SELECT COUNT(*) FROM auth_user"), strings.Contains(last, "auth_user SET"):
		return "", errors.New("ERROR 1146: Table 'app.auth_user' doesn't exist")
	case strings.Contains(last, "email_verified_at"):
		d.unconfirmed = false
	case strings.Contains(last, "must_change_password"):
		d.mustChange = false
	case strings.Contains(last, "SET role = 'admin'"):
		d.noRole = false
	case strings.Contains(last, "UPDATE"):
		return "", errors.New("ERROR 1054: Unknown column")
	}
	return d.shop.Exec(ctx, component, env, command...)
}

func (d *door) Restart(ctx context.Context, component string) error {
	d.broken = false
	return d.shop.Restart(ctx, component)
}

func (d *door) Logs(context.Context, string) (string, error) {
	if !d.tables {
		return "app-1 | error: relation \"users\" does not exist\n", nil
	}
	return "app-1 | started\n", nil
}

// Prepare creates the tables and the test users with the hash of the project.
func (d *door) Prepare(_ context.Context, users []seed.UserRecord) ([]string, error) {
	d.tables = true
	for _, u := range users {
		d.users[u.Login] = u.Password
	}
	return nil, nil
}

func (d *door) Check(_ context.Context, users []seed.UserRecord) ([]explore.Login, error) {
	d.checks++
	var out []explore.Login
	for _, u := range users {
		l := explore.Login{Role: u.Role, Login: u.Login, Page: "/login", URL: "/login"}
		switch {
		case d.broken || !d.tables:
			l.Error = "login rejected: HTTP 500 at /login"
		case d.page != "" && u.Page != d.page:
			l.Error = "no login form with a password field"
		case d.users[u.Login] != u.Password:
			l.Error = "login rejected: HTTP 200 at /login"
		case d.unconfirmed:
			l.URL, l.Error = "/email/verify", "login rejected: HTTP 200 at /email/verify"
		case d.mustChange:
			l.URL, l.Error = "/password/change", "login rejected: HTTP 200 at /password/change"
		case d.noRole:
			l.Error = "it signs in, but without the permissions of its role, refused at /admin"
		default:
			l.OK, l.Error, l.URL = true, "", "/dashboard"
		}
		out = append(out, l)
	}
	return out, nil
}

func enter(t *testing.T, d *door, gw llm.Gateway) ready.Outcome {
	t.Helper()
	task := ready.Task{SrcDir: t.TempDir(), App: "app", Components: []string{"app", "db"}, Data: d,
		Database: &ready.Database{Component: "db", Engine: sandbox.EngineMySQL},
		Users:    []seed.UserRecord{{Role: "admin", Login: "ana@shop.test", Password: secret}}}
	out, err := ready.New(gw, nil).Leave(context.Background(), task, d, d)
	require.NoError(t, err)
	return out
}

func actions(out ready.Outcome) []string {
	var got []string
	for _, x := range out.Tried {
		got = append(got, string(x.Cause)+": "+x.Action)
	}
	return got
}

// Encargo 2: one test for each cause, without a model. Only the user who enters counts, and what changes the data is
// kept as a command.
func TestGuided_EachCause(t *testing.T) {
	for name, tc := range map[string]struct {
		setup func(d *door)
		tried []string
	}{
		"no tables":       {func(d *door) { d.tables = false }, []string{"no_tables: restart", "no_tables: prepare"}},
		"no user":         {func(d *door) { delete(d.users, "ana@shop.test") }, []string{"no_user: prepare"}},
		"bad password":    {func(d *door) { d.users["ana@shop.test"] = "other" }, []string{"bad_password: prepare"}},
		"unconfirmed":     {func(d *door) { d.unconfirmed = true }, []string{"unconfirmed: email_verified_at"}},
		"password change": {func(d *door) { d.mustChange = true }, []string{"password_change: must_change_password"}},
		"wrong role":      {func(d *door) { d.noRole = true }, []string{"wrong_role: role"}},
		"other page":      {func(d *door) { d.page = "/admin/login/" }, []string{"other_page: page /admin/login/"}},
		"server error":    {func(d *door) { d.broken = true }, []string{"server_error: restart"}},
	} {
		d := newDoor()
		d.users["ana@shop.test"] = secret
		tc.setup(d)

		out := enter(t, d, nil)

		require.True(t, out.Logins[0].OK, name)
		assert.Equal(t, tc.tried, actions(out), name)
		assert.True(t, out.Tried[len(out.Tried)-1].Entered, name)
	}
}

// Encargo 2: what changes the data is kept, to repeat it when the system is built again; a page is kept in the user.
func TestGuided_KeepsWhatChanged(t *testing.T) {
	d := newDoor()
	d.users["ana@shop.test"], d.unconfirmed = secret, true
	out := enter(t, d, nil)
	require.Len(t, out.Commands, 1)
	assert.Equal(t, "db", out.Commands[0].Component)
	assert.Contains(t, out.Commands[0].Command, "email_verified_at")
	assert.Contains(t, out.Commands[0].Command, `mysql -u root -p"$MYSQL_ROOT_PASSWORD"`)

	d = &door{shop: &shop{users: map[string]string{}}}
	out = enter(t, d, nil)
	assert.Contains(t, out.Commands, ready.Command{Prepare: true, Why: "Bunji: prepare the data again"})

	d = newDoor()
	d.users["ana@shop.test"], d.page = secret, "/admin/login/"
	out = enter(t, d, nil)
	assert.Equal(t, "/admin/login/", out.Users[0].Page)
}

// Encargo 2: an action that fixes nothing is not repeated, and a column that is not there is no action.
func TestGuided_NothingIsRepeated(t *testing.T) {
	d := newDoor()
	d.users["ana@shop.test"], d.noRole = secret, true
	nothing := &stubborn{door: d}

	task := ready.Task{App: "app", Components: []string{"app", "db"}, Data: nothing,
		Database: &ready.Database{Component: "db", Engine: sandbox.EnginePostgres},
		Users:    []seed.UserRecord{{Role: "admin", Login: "ana@shop.test", Password: secret}}}
	out, err := ready.New(nil, nil).Leave(context.Background(), task, nothing, nothing)

	require.NoError(t, err)
	assert.False(t, out.Logins[0].OK)
	assert.Empty(t, out.Tried, "no change of a row could run")
	for _, c := range nothing.door.executed {
		assert.Equal(t, 1, countOf(nothing.door.executed, c), c)
	}
	assert.Empty(t, out.Commands)
}

// stubborn is a door where no change of a row runs.
type stubborn struct{ door *door }

func (s *stubborn) Exec(_ context.Context, _ string, _ map[string]string, command ...string) (string, error) {
	s.door.executed = append(s.door.executed, command[len(command)-1])
	return "", errors.New("ERROR: column does not exist")
}
func (s *stubborn) Restart(context.Context, string) error        { return nil }
func (s *stubborn) Logs(context.Context, string) (string, error) { return "", nil }
func (s *stubborn) Prepare(ctx context.Context, u []seed.UserRecord) ([]string, error) {
	return s.door.Prepare(ctx, u)
}
func (s *stubborn) Check(ctx context.Context, u []seed.UserRecord) ([]explore.Login, error) {
	return s.door.Check(ctx, u)
}

func countOf(xs []string, x string) int {
	n := 0
	for _, y := range xs {
		if y == x {
			n++
		}
	}
	return n
}

// Encargo 2: when nothing of Bunji helps, the agent works as before, and it is told what was tried.
func TestGuided_TheAgentStaysLast(t *testing.T) {
	d := newDoor()
	d.users["ana@shop.test"] = "other"
	m := &model{answers: []string{`{"why":"see","look":[{"list":"."}]}`, `{"stop":"no way in"}`}}
	gw, err := llm.New(llm.Config{Model: "m"}, llm.Deps{Provider: m})
	require.NoError(t, err)

	task := ready.Task{SrcDir: t.TempDir(), App: "app", Components: []string{"app", "db"}, Data: noData{},
		Database: &ready.Database{Component: "db", Engine: sandbox.EngineMySQL},
		Users:    []seed.UserRecord{{Role: "admin", Login: "ana@shop.test", Password: secret}}}
	out, err := ready.New(gw, nil).Leave(context.Background(), task, d, d)

	require.NoError(t, err)
	assert.Equal(t, 2, out.Turns)
	assert.Equal(t, "no way in", out.Stopped)
	assert.Equal(t, []string{"bad_password: prepare"}, actions(out))
	assert.False(t, out.Tried[0].Entered)
	assert.Contains(t, m.told(), "Bunji read the cause of role admin as bad_password and tried prepare")
}

// noData prepares nothing.
type noData struct{}

func (noData) Prepare(context.Context, []seed.UserRecord) ([]string, error) { return nil, nil }
