package synth

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// ownedRows is how many rows of each table a test user gets.
const ownedRows = 5

var (
	// ownerColumn matches the column of the person that a row belongs to, when a table points to the users more than
	// once.
	ownerColumn = regexp.MustCompile(`(?i)^(?:id_?)?(?:user|owner|customer|client|author|account|member|student|` +
		`patient|seller|buyer|usuario|cliente|autor|propietario)s?(?:_?id)?$`)
	// accessTable matches the tables that say what a user may do, which its role already decided.
	accessTable = regexp.MustCompile(`(?i)role|permission|group|session|token|password|migration`)
)

// Own makes the test users the owners of some of the generated rows. The rows were given to anybody, and a user without
// an account, an order or a message sees empty pages, without their forms or the way to the detail of a record: the
// customer of Martoquinz_Bank_web had no bank account. It returns how many tables have rows of theirs.
func Own(ctx context.Context, cfg Config, filled []TableReport, logins []string) (int, error) {
	schema, err := Introspect(ctx, cfg.Runner, cfg.Engine, cfg.Database)
	if err != nil {
		return 0, err
	}
	owned := 0
	for _, users := range schema.Tables {
		owners := ownersIn(ctx, cfg, users, logins)
		if len(owners) == 0 {
			continue
		}
		letIn(ctx, cfg, users, users.PK[0], owners)
		for _, t := range schema.Tables {
			column := ownerOf(t, users.Name)
			generated := slices.ContainsFunc(filled, func(r TableReport) bool {
				return r.Name == t.Name && !r.Skipped && r.Rows > 0
			})
			if column == "" || !generated || t.Name == users.Name || len(t.PK) != 1 || accessTable.MatchString(t.Name) {
				continue
			}
			if giveRows(ctx, cfg, t, column, ownersOf(t, owners)) {
				owned++
			}
			letIn(ctx, cfg, t, column, owners)
		}
	}
	return owned, nil
}

// owner is a test user in a table of users, with its key as a literal.
type owner struct{ id, login, role string }

// ownersIn returns the test users that are in a table of users.
func ownersIn(ctx context.Context, cfg Config, t Table, logins []string) []owner {
	if len(t.PK) != 1 || column(t, passwordColumn) == nil {
		return nil
	}
	d := dialect{cfg.Engine}
	var owners []owner
	for _, login := range logins {
		c := loginColumn(t, login)
		if c == nil {
			continue
		}
		out, err := cfg.Runner.Query(ctx, fmt.Sprintf("SELECT %s FROM %s WHERE %s=%s LIMIT 1", d.ident(t.PK[0]),
			d.ident(t.Name), d.ident(c.Name), d.literal(login)))
		if id := strings.TrimSpace(out); err == nil && id != "" {
			owners = append(owners, owner{d.literal(id), login, cfg.RoleOf[login]})
		}
	}
	return owners
}

// ownersOf returns the users that can have a row of t: only the ones of its role when the table is called as one, since
// it is what the application keeps of them (the students of cbt-flask).
func ownersOf(t Table, owners []owner) []owner {
	name := strings.ToLower(t.Name)
	var own []owner
	for _, o := range owners {
		if o.role != "" && strings.Contains(name, strings.ToLower(o.role)) {
			own = append(own, o)
		}
	}
	if len(own) > 0 {
		return own
	}
	return owners
}

// ownerOf returns the column of t with the user that a row belongs to, or "".
func ownerOf(t Table, users string) string {
	first := ""
	for _, fk := range t.FKs {
		if fk.RefTable != users {
			continue
		}
		if ownerColumn.MatchString(fk.Column) {
			return fk.Column
		}
		if first == "" {
			first = fk.Column
		}
	}
	return first
}

// giveRows shares the first rows of a table among the users, and reports whether some got theirs. A rule of the table,
// such as one profile for each user, may only let them have one, or none when the user already has it.
func giveRows(ctx context.Context, cfg Config, t Table, column string, users []owner) bool {
	d := dialect{cfg.Engine}
	key, each := d.ident(t.PK[0]), ownedRows
	if cfg.Single != nil && cfg.Single(t.Name) {
		each = 1
	}
	out, err := cfg.Runner.Query(ctx, fmt.Sprintf("SELECT %s FROM %s ORDER BY %s LIMIT %d", key, d.ident(t.Name), key,
		len(users)*each))
	if err != nil {
		return false
	}
	rows := strings.Fields(out)
	given := false
	for i, user := range users {
		var mine []string
		for j := i; j < len(rows); j += len(users) {
			mine = append(mine, d.literal(rows[j]))
		}
		got := false
		for _, some := range [][]string{mine, mine[:min(1, len(mine))]} {
			if len(some) == 0 {
				break
			}
			if _, err := cfg.Runner.Query(ctx, fmt.Sprintf("UPDATE %s SET %s=%s WHERE %s IN (%s)", d.ident(t.Name),
				d.ident(column), user.id, key, strings.Join(some, ", "))); err == nil {
				got = true
				break
			}
		}
		if !got && len(rows) > 0 {
			got = addRow(ctx, cfg, t, column, user, rows[0])
		}
		given = given || got
	}
	return given
}

// addRow gives a user a copy of a row, and reports whether the table took it. A table with one row for each user has as
// many as there were users before the ones of the test.
func addRow(ctx context.Context, cfg Config, t Table, column string, user owner, from string) bool {
	d := dialect{cfg.Engine}
	var names, values []string
	for _, c := range t.Columns {
		if c.Name == t.PK[0] {
			continue
		}
		value := uniqueCopy(d, t, c, user.login)
		if c.Name == column {
			value = user.id
		}
		names, values = append(names, d.ident(c.Name)), append(values, value)
	}
	_, err := cfg.Runner.Query(ctx, fmt.Sprintf("INSERT INTO %s (%s) SELECT %s FROM %s WHERE %s=%s", d.ident(t.Name),
		strings.Join(names, ", "), strings.Join(values, ", "), d.ident(t.Name), d.ident(t.PK[0]), d.literal(from)))
	return err == nil
}
