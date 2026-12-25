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
		ids := userKeys(ctx, cfg, users, logins)
		if len(ids) == 0 {
			continue
		}
		for _, t := range schema.Tables {
			column := ownerOf(t, users.Name)
			generated := slices.ContainsFunc(filled, func(r TableReport) bool {
				return r.Name == t.Name && !r.Skipped && r.Rows > 0
			})
			if column == "" || !generated || t.Name == users.Name || len(t.PK) != 1 || accessTable.MatchString(t.Name) {
				continue
			}
			if giveRows(ctx, cfg, t, column, ids) {
				owned++
			}
		}
	}
	return owned, nil
}

// userKeys returns the literal keys of the test users that are in a table of users.
func userKeys(ctx context.Context, cfg Config, t Table, logins []string) []string {
	if len(t.PK) != 1 || column(t, passwordColumn) == nil {
		return nil
	}
	d := dialect{cfg.Engine}
	var ids []string
	for _, login := range logins {
		c := loginColumn(t, login)
		if c == nil {
			continue
		}
		out, err := cfg.Runner.Query(ctx, fmt.Sprintf("SELECT %s FROM %s WHERE %s=%s LIMIT 1", d.ident(t.PK[0]),
			d.ident(t.Name), d.ident(c.Name), d.literal(login)))
		if id := strings.TrimSpace(out); err == nil && id != "" {
			ids = append(ids, d.literal(id))
		}
	}
	return ids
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
func giveRows(ctx context.Context, cfg Config, t Table, column string, users []string) bool {
	d := dialect{cfg.Engine}
	key := d.ident(t.PK[0])
	out, err := cfg.Runner.Query(ctx, fmt.Sprintf("SELECT %s FROM %s ORDER BY %s LIMIT %d", key, d.ident(t.Name), key,
		len(users)*ownedRows))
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
		for _, some := range [][]string{mine, mine[:min(1, len(mine))]} {
			if len(some) == 0 {
				break
			}
			if _, err := cfg.Runner.Query(ctx, fmt.Sprintf("UPDATE %s SET %s=%s WHERE %s IN (%s)", d.ident(t.Name),
				d.ident(column), user, key, strings.Join(some, ", "))); err == nil {
				given = true
				break
			}
		}
	}
	return given
}
