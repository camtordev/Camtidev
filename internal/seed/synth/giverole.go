package synth

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// userKey matches the column of a table between users and roles with the key of the user, when no foreign key says it:
// the ones of Laravel have model_id.
var userKey = regexp.MustCompile(`(?i)^(?:user|usuario|account|member|admin|model)_?id$|^id_?(?:user|usuario)$`)

// link is a table between the users and their roles.
type link struct {
	table      Table
	user, role string
	roles      FK
}

// GiveRole gives its role to a test user that is in the database already, where the role is a row of another table:
// the key in its own row and the rows of the tables between users and roles that Run filled. It does nothing when the
// role is not there. An administrator also gets the column that says so.
func GiveRole(ctx context.Context, cfg Config, filled []TableReport, u User) error {
	s, err := Introspect(ctx, cfg.Runner, cfg.Engine, cfg.Database)
	if err != nil {
		return err
	}
	roles := slices.ContainsFunc(s.Tables, func(t Table) bool { return isRoleTable(s, t) })
	text := hasTextRoles(s)
	if !roles && !text && !adminRole.MatchString(u.Role) {
		return nil
	}
	users, id, err := rowOfUser(ctx, cfg, s, u)
	if err != nil || id == "" {
		return err
	}
	problems := []error{adminFlag(ctx, cfg, users, id, u), ownKey(ctx, cfg, s, users, id, u)}
	if text {
		problems = append(problems, giveTextRoles(ctx, cfg, s, users, id, u))
	}
	if !roles {
		return errors.Join(problems...)
	}
	for _, t := range s.Tables {
		generated := slices.ContainsFunc(filled, func(r TableReport) bool { return r.Name == t.Name && !r.Skipped })
		l, ok := linkOf(s, t, users)
		if !generated || !ok {
			continue
		}
		if key := keyOfRole(ctx, cfg, s, l.roles, u.Role); key != "" {
			problems = append(problems, l.point(ctx, cfg, id, key, u.Model))
		}
	}
	return errors.Join(problems...)
}

// rowOfUser returns the table and the key of the row of a user.
func rowOfUser(ctx context.Context, cfg Config, s Schema, u User) (Table, string, error) {
	d := dialect{cfg.Engine}
	for _, t := range byRole(s.Tables, u.Role) {
		login := loginColumn(t, u.Login)
		if login == nil || column(t, passwordColumn) == nil || len(t.PK) != 1 {
			continue
		}
		out, err := cfg.Runner.Query(ctx, fmt.Sprintf("SELECT %s FROM %s WHERE %s=%s", d.ident(t.PK[0]),
			d.ident(t.Name), d.ident(login.Name), d.literal(u.Login)))
		if err != nil {
			return Table{}, "", fmt.Errorf("synth: find %s: %w", u.Login, err)
		}
		if found := rows(out); len(found) == 1 {
			return t, found[0][0], nil
		}
	}
	return Table{}, "", nil
}

// adminFlag marks an administrator in the column that says who is one, which may be there besides its role
// (online-voting-system lets nobody in without its is_admin).
func adminFlag(ctx context.Context, cfg Config, users Table, id string, u User) error {
	d := dialect{cfg.Engine}
	c := column(users, adminColumn)
	if !adminRole.MatchString(u.Role) || c == nil || !isFlag(*c) {
		return nil
	}
	if _, err := cfg.Runner.Query(ctx, fmt.Sprintf("UPDATE %s SET %s=%s WHERE %s=%s", d.ident(users.Name),
		d.ident(c.Name), d.boolean(true), d.ident(users.PK[0]), d.literal(id))); err != nil {
		return fmt.Errorf("synth: administrator %s: %w", u.Login, err)
	}
	return nil
}

// ownKey writes the key of the role in the row of the user.
func ownKey(ctx context.Context, cfg Config, s Schema, users Table, id string, u User) error {
	d := dialect{cfg.Engine}
	for _, c := range users.Columns {
		fk, ok := roleOf(s, users, c)
		if !ok {
			continue
		}
		key := keyOfRole(ctx, cfg, s, fk, u.Role)
		if key == "" {
			continue
		}
		if _, err := cfg.Runner.Query(ctx, fmt.Sprintf("UPDATE %s SET %s=%s WHERE %s=%s", d.ident(users.Name),
			d.ident(c.Name), d.literal(key), d.ident(users.PK[0]), d.literal(id))); err != nil {
			return fmt.Errorf("synth: role of %s: %w", u.Login, err)
		}
	}
	return nil
}

// roleOf returns the table of roles that a column points to.
func roleOf(s Schema, t Table, c Column) (FK, bool) {
	fk, ok := roleTable(s, t, c)
	if !ok {
		return FK{}, false
	}
	roles, ok := s.Table(fk.RefTable)
	return fk, ok && isRoleTable(s, *roles)
}

// linkOf returns a table as the one between users and roles, and whether it is one.
func linkOf(s Schema, t, users Table) (link, bool) {
	l := link{table: t}
	if t.Name == users.Name || isRoleTable(s, t) {
		return l, false
	}
	for _, c := range t.Columns {
		at := slices.IndexFunc(t.FKs, func(fk FK) bool { return fk.Column == c.Name })
		if fk, ok := roleOf(s, t, c); ok {
			l.role, l.roles = c.Name, fk
		} else if at >= 0 && t.FKs[at].RefTable == users.Name || at < 0 && userKey.MatchString(c.Name) {
			l.user = c.Name
		}
	}
	return l, l.role != "" && l.user != ""
}

// point leaves in the table only the role with a key for a user: in one of its rows or, when it has none, in a copy of
// another one, whose other values the database accepts.
func (l link) point(ctx context.Context, cfg Config, id, key, model string) error {
	d := dialect{cfg.Engine}
	table, user, role := d.ident(l.table.Name), d.ident(l.user), d.ident(l.role)
	mine := user + "=" + d.literal(id)
	kind := strings.TrimSuffix(l.user, "_id") + "_type" // the class of the user, in the tables for several of them
	_, typed := l.table.Column(kind)
	typed = typed && model != "" && kind != l.user+"_type"
	out, err := cfg.Runner.Query(ctx, fmt.Sprintf("SELECT %s FROM %s WHERE %s ORDER BY 1", role, table, mine))
	if err != nil {
		return fmt.Errorf("synth: roles in %s: %w", l.table.Name, err)
	}
	statements := []string{l.copied(d, id, key, kind, map[bool]string{true: model}[typed])}
	if has := rows(out); len(has) > 0 {
		keep := has[0][0]
		if slices.ContainsFunc(has, func(row []string) bool { return row[0] == key }) {
			keep = key
		}
		set := role + "=" + d.literal(key)
		if typed {
			set += ", " + d.ident(kind) + "=" + d.literal(model)
		}
		statements = []string{fmt.Sprintf("DELETE FROM %s WHERE %s AND %s<>%s", table, mine, role, d.literal(keep)),
			fmt.Sprintf("UPDATE %s SET %s WHERE %s", table, set, mine)}
	}
	for _, sql := range statements {
		if _, err := cfg.Runner.Query(ctx, sql); err != nil {
			return fmt.Errorf("synth: role in %s: %w", l.table.Name, err)
		}
	}
	return nil
}

// copied returns the statement that adds a row for a user with the other values of one that is there. model is the
// class of the user for the column kind, or "" to leave the one of the row.
func (l link) copied(d dialect, id, key, kind, model string) string {
	columns, values := []string{}, []string{}
	for _, c := range l.table.Columns {
		value := d.ident(c.Name)
		switch {
		case c.Name == l.user:
			value = d.literal(id)
		case c.Name == l.role:
			value = d.literal(key)
		case c.Auto:
			continue
		case c.Name == kind && model != "":
			value = d.literal(model)
		}
		columns, values = append(columns, d.ident(c.Name)), append(values, value)
	}
	table := d.ident(l.table.Name)
	return fmt.Sprintf("INSERT INTO %s (%s) SELECT %s FROM %s LIMIT 1", table, strings.Join(columns, ", "),
		strings.Join(values, ", "), table)
}
