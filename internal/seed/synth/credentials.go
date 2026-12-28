package synth

import (
	"context"
	"crypto/sha256"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

var (
	providerColumn  = regexp.MustCompile(`(?i)^provider_?id$`)
	accountIDColumn = regexp.MustCompile(`(?i)^account_?id$`)
	userIDColumn    = regexp.MustCompile(`(?i)^user_?id$`)
	verifiedColumn  = regexp.MustCompile(`(?i)^email_?verified$`)
	stampColumn     = regexp.MustCompile(`(?i)^(?:created|updated)_?at$`)
)

// credentials is the way of better-auth: the table of the users has no password, and the one of the accounts keeps
// it in a row whose provider is "credential" (E-109).
type credentials struct {
	users, accounts Table
	login, user     string
}

// credentialsIn returns the tables of better-auth in s, and whether there are.
func credentialsIn(s Schema, login string) (credentials, bool) {
	for _, a := range s.Tables {
		user, provider, password := column(a, userIDColumn), column(a, providerColumn), column(a, passwordColumn)
		if user == nil || provider == nil || password == nil || column(a, accountIDColumn) == nil || len(a.PK) != 1 {
			continue
		}
		fk := slices.IndexFunc(a.FKs, func(fk FK) bool { return fk.Column == user.Name })
		if fk < 0 {
			continue
		}
		u, ok := s.Table(a.FKs[fk].RefTable)
		if !ok || column(*u, passwordColumn) != nil || len(u.PK) != 1 {
			continue
		}
		if l := loginColumn(*u, login); l != nil {
			return credentials{users: *u, accounts: a, login: l.Name, user: user.Name}, true
		}
	}
	return credentials{}, false
}

// takeAccount gives a generated user of better-auth to the test user and writes its account with the password. It
// returns the table of the users, or "" when the database is not one of better-auth.
func takeAccount(ctx context.Context, cfg Config, s Schema, filled []TableReport, u User, at int) (string, error) {
	c, ok := credentialsIn(s, u.Login)
	if !ok || !slices.ContainsFunc(filled, func(r TableReport) bool {
		return r.Name == c.users.Name && !r.Skipped && r.Rows > at
	}) {
		return "", nil
	}
	d := dialect{cfg.Engine}
	key := d.ident(c.users.PK[0])
	id, err := cfg.Runner.Query(ctx, fmt.Sprintf("SELECT %s FROM %s WHERE %s=%s", key, d.ident(c.users.Name),
		d.ident(c.login), d.literal(u.Login)))
	if err == nil && strings.TrimSpace(id) == "" {
		id, err = cfg.Runner.Query(ctx, fmt.Sprintf("SELECT %s FROM %s ORDER BY %s LIMIT 1 OFFSET %d", key,
			d.ident(c.users.Name), key, at))
	}
	if err != nil {
		return "", fmt.Errorf("synth: user %s: %w", u.Login, err)
	}
	if err := c.write(ctx, cfg, s, strings.TrimSpace(id), u); err != nil {
		return "", fmt.Errorf("synth: user %s: %w", u.Login, err)
	}
	return c.users.Name, nil
}

// write makes the user with the key id the test user, with its mail confirmed, and leaves it one account with the
// password.
func (c credentials) write(ctx context.Context, cfg Config, s Schema, id string, u User) error {
	d := dialect{cfg.Engine}
	sets := []string{d.ident(c.login) + "=" + d.literal(u.Login)}
	for _, col := range c.users.Columns {
		if verifiedColumn.MatchString(col.Name) && isFlag(col) {
			sets = append(sets, d.ident(col.Name)+"="+d.boolean(true))
		}
	}
	sets = append(sets, roleSets(ctx, cfg, s, c.users, u)...)
	statements := []string{
		fmt.Sprintf("UPDATE %s SET %s WHERE %s=%s", d.ident(c.users.Name), strings.Join(sets, ", "),
			d.ident(c.users.PK[0]), d.literal(id)),
		fmt.Sprintf("DELETE FROM %s WHERE %s=%s", d.ident(c.accounts.Name), d.ident(c.user), d.literal(id)),
		c.account(d, id, u.Password),
	}
	for _, sql := range statements {
		if _, err := cfg.Runner.Query(ctx, sql); err != nil {
			return err
		}
	}
	return nil
}

// account is the row of the account with the password: the other columns that cannot be empty get the time of now.
func (c credentials) account(d dialect, id, password string) string {
	var cols, values []string
	add := func(col, value string) { cols, values = append(cols, d.ident(col)), append(values, value) }
	for _, col := range c.accounts.Columns {
		switch {
		case col.Name == c.accounts.PK[0] && !col.Auto:
			add(col.Name, d.literal(accountKey(id)))
		case col.Name == c.user, accountIDColumn.MatchString(col.Name):
			add(col.Name, d.literal(id))
		case providerColumn.MatchString(col.Name):
			add(col.Name, d.literal("credential"))
		case passwordColumn.MatchString(col.Name):
			add(col.Name, d.literal(password))
		case stampColumn.MatchString(col.Name) && !col.Nullable:
			add(col.Name, "CURRENT_TIMESTAMP")
		}
	}
	return fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s)", d.ident(c.accounts.Name), strings.Join(cols, ", "),
		strings.Join(values, ", "))
}

// accountKey returns the key of the account of a user, always the same: a UUID, which fits a column of that type, a
// text and the 36 characters that the schemas of better-auth often leave.
func accountKey(user string) string {
	h := sha256.Sum256([]byte("bunji account " + user))
	return fmt.Sprintf("%x-%x-4%03x-8%03x-%x", h[:4], h[4:6], int(h[6]), int(h[7]), h[8:14])
}
