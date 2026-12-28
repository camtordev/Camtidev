package synth

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

var (
	// roleText matches the column of a table apart that keeps the name of a role as text: the authorities of Spring
	// Security and the roles of an @ElementCollection of JPA (E-109).
	roleText = regexp.MustCompile(`(?i)^(?:roles?|authorit(?:y|ies)|role_?name|user_?roles?)$`)
	// authority matches the column of Spring Security, whose values begin with ROLE_ for hasRole.
	authority = regexp.MustCompile(`(?i)^authorit(?:y|ies)$`)
	// loginRef matches the column that names the user by its login, as the authorities of Spring Security do.
	loginRef = regexp.MustCompile(`(?i)^(?:user_?name|login|email)$`)
)

// textLink is a table apart with the roles of the users as text, one row for each role of a user.
type textLink struct {
	table Table
	// user is the column of the user, which has its key or, when byLogin, its login.
	user    string
	byLogin bool
	role    Column
}

// textLinkOf returns t as a table with the roles of the users as text, and whether it is one. Every other column must
// be filled by the database or may be empty, so a row can be written with the user and the role alone.
func textLinkOf(s Schema, t, users Table) (textLink, bool) {
	l := textLink{table: t}
	if t.Name == users.Name || isRoleTable(s, t) || column(t, passwordColumn) != nil {
		return l, false
	}
	for _, c := range t.Columns {
		if !l.take(c, users) && !c.Auto && !c.Nullable {
			return l, false
		}
	}
	return l, l.user != "" && l.role.Name != ""
}

// take keeps c when it is the column of the role or of the user, and reports whether it is.
func (l *textLink) take(c Column, users Table) bool {
	fk := slices.IndexFunc(l.table.FKs, func(fk FK) bool { return fk.Column == c.Name })
	switch {
	case roleText.MatchString(c.Name) && fk < 0 && (isText(c) || len(c.Enum) > 0):
		l.role = c
	case fk >= 0 && l.table.FKs[fk].RefTable == users.Name || fk < 0 && userKey.MatchString(c.Name):
		l.user = c.Name
	case fk < 0 && loginRef.MatchString(c.Name) && isText(c) && authorityTable(l.table):
		l.user, l.byLogin = c.Name, true
	default:
		return false
	}
	return true
}

// authorityTable reports whether t has the column of the authorities of Spring Security.
func authorityTable(t Table) bool {
	return slices.ContainsFunc(t.Columns, func(c Column) bool { return authority.MatchString(c.Name) })
}

// give leaves in the table only the role of the user, as the code of the application writes it.
func (l textLink) give(ctx context.Context, cfg Config, id, login string, u User) error {
	value := roleTextOf(l.role, u)
	if value == "" {
		return nil
	}
	key := id
	if l.byLogin {
		key = login
	}
	d := dialect{cfg.Engine}
	table, user := d.ident(l.table.Name), d.ident(l.user)
	for _, sql := range []string{fmt.Sprintf("DELETE FROM %s WHERE %s=%s", table, user, d.literal(key)),
		fmt.Sprintf("INSERT INTO %s (%s, %s) VALUES (%s, %s)", table, user, d.ident(l.role.Name), d.literal(key),
			d.literal(value))} {
		if _, err := cfg.Runner.Query(ctx, sql); err != nil {
			return fmt.Errorf("synth: role in %s: %w", l.table.Name, err)
		}
	}
	return nil
}

// roleTextOf returns the text that a column of roles keeps for the role of a user: the value of its list, the word of
// the code, or the role in capitals, with ROLE_ in an authority of Spring Security; "" when it does not fit.
func roleTextOf(c Column, u User) string {
	if len(c.Enum) > 0 {
		return wordOf(c.Enum, u.Role)
	}
	value := wordOf(u.Words, u.Role)
	if value == "" {
		value = strings.ToUpper(strings.TrimPrefix(strings.ToLower(u.Role), "role_"))
		if authority.MatchString(c.Name) {
			value = "ROLE_" + value
		}
	}
	if c.Len > 0 && len(value) > c.Len {
		return ""
	}
	return value
}

// giveTextRoles writes the role of the user in every table apart with roles as text.
func giveTextRoles(ctx context.Context, cfg Config, s Schema, users Table, id string, u User) error {
	for _, t := range s.Tables {
		if l, ok := textLinkOf(s, t, users); ok {
			if err := l.give(ctx, cfg, id, u.Login, u); err != nil {
				return err
			}
		}
	}
	return nil
}

// hasTextRoles reports whether some table keeps the roles of the users as text.
func hasTextRoles(s Schema) bool {
	for _, users := range s.Tables {
		if column(users, passwordColumn) == nil {
			continue
		}
		if slices.ContainsFunc(s.Tables, func(t Table) bool { _, ok := textLinkOf(s, t, users); return ok }) {
			return true
		}
	}
	return false
}
