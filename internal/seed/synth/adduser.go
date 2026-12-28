package synth

import (
	"context"
	"fmt"
	"slices"
	"strings"
)

// addUser adds a test user to the users that the project brought, as a copy of the first one with its own login and
// password, and returns the name of the table: no row of the author changes. It returns "" when there is no such table,
// when the login is already there, which is a user of the author, or when its rules do not let a copy in.
func addUser(ctx context.Context, cfg Config, s Schema, u User) (string, error) {
	d := dialect{cfg.Engine}
	users := usersOf(s, u.Role)
	for _, t := range byRole(s.Tables, u.Role) {
		login, password := loginColumn(t, u.Login), column(t, passwordColumn)
		if !users(t.Name) || login == nil || password == nil || len(t.PK) != 1 ||
			password.Len > 0 && len(u.Password) > password.Len {
			continue
		}
		find := fmt.Sprintf("SELECT %s FROM %s WHERE %s=%s LIMIT 1", d.ident(t.PK[0]), d.ident(t.Name),
			d.ident(login.Name), d.literal(u.Login))
		if out, err := cfg.Runner.Query(ctx, find); err != nil || strings.TrimSpace(out) != "" {
			return "", err
		}
		if _, err := cfg.Runner.Query(ctx, copyFirst(d, t, login.Name, password.Name, u)); err != nil {
			continue
		}
		out, err := cfg.Runner.Query(ctx, find)
		id := strings.TrimSpace(out)
		if err != nil || id == "" {
			continue // the table was empty
		}
		if err := writeUser(ctx, cfg, s, t, login.Name, password.Name, u, id); err != nil {
			return "", fmt.Errorf("synth: user %s: %w", u.Login, err)
		}
		return t.Name, nil
	}
	return "", nil
}

// copyFirst returns the statement that adds a copy of the first row of t with another login and password. The database
// gives the key, unless it is the login, and a value that must be unique is left out or takes the login.
func copyFirst(d dialect, t Table, login, password string, u User) string {
	var names, values []string
	for _, c := range t.Columns {
		value := uniqueCopy(d, t, c, u.Login)
		switch c.Name {
		case login: // also when it is the key, as the name of a user of Spring Security
			value = d.literal(u.Login)
		case t.PK[0]:
			continue
		case password:
			value = d.literal(u.Password)
		}
		names, values = append(names, d.ident(c.Name)), append(values, value)
	}
	return fmt.Sprintf("INSERT INTO %s (%s) SELECT %s FROM %s ORDER BY %s LIMIT 1", d.ident(t.Name),
		strings.Join(names, ", "), strings.Join(values, ", "), d.ident(t.Name), d.ident(t.PK[0]))
}

// uniqueCopy returns what a copy of a row takes for a column: the same, but a value that must be unique is left out or
// is the login of a user.
func uniqueCopy(d dialect, t Table, c Column, login string) string {
	unique := slices.ContainsFunc(t.Uniques, func(g []string) bool { return len(g) == 1 && g[0] == c.Name })
	switch {
	case unique && c.Nullable:
		return "NULL"
	case unique && isText(c):
		if c.Len > 0 && len(login) > c.Len {
			login = login[:c.Len]
		}
		return d.literal(login)
	}
	return d.ident(c.Name)
}
