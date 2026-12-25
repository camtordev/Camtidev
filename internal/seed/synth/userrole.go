package synth

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

var (
	roleColumn = regexp.MustCompile(`(?i)^(user_?)?(role|rol|type|tipo|level)$`)
	// roleKey matches the column with the key of a role, and gives the name of its table in singular.
	roleKey = regexp.MustCompile(`(?i)^(?:(\w*(?:role|rol|type|tipo|level))_?id|` +
		`id_?(\w*(?:role|rol|type|tipo|level)))$`)
	// titleColumn matches the column of a table of roles with their name.
	titleColumn = regexp.MustCompile(`(?i)^(role_?|rol_?|type_?)?(name|title|slug|nombre|label|role|rol|code)$`)
)

// sameRoles are the names that applications give to one role.
var sameRoles = [][]string{{"admin", "administrator", "administrador"}, {"user", "usuario"},
	{"customer", "client", "cliente"}}

// roleSets returns what a user takes in the columns with its role, without the ones where the role is not found.
func roleSets(ctx context.Context, cfg Config, s Schema, t Table, u User) []string {
	d := dialect{cfg.Engine}
	var out []string
	for _, c := range t.Columns {
		if !roleColumn.MatchString(c.Name) && !roleKey.MatchString(c.Name) {
			continue
		}
		value := ""
		if fk, ok := roleTable(s, t, c); ok {
			value = keyOfRole(ctx, cfg, s, fk, u.Role)
		} else {
			value = roleValue(c, u)
		}
		if value != "" {
			out = append(out, d.ident(c.Name)+"="+d.literal(value))
		}
	}
	return out
}

// roleTable returns the table that a column with a role points to, by its foreign key or, without one, by its name:
// role_id is of roles.
func roleTable(s Schema, t Table, c Column) (FK, bool) {
	if i := slices.IndexFunc(t.FKs, func(fk FK) bool { return fk.Column == c.Name }); i >= 0 {
		return t.FKs[i], true
	}
	m := roleKey.FindStringSubmatch(c.Name)
	if m == nil {
		return FK{}, false
	}
	name := strings.ToLower(m[1] + m[2])
	for _, other := range s.Tables {
		if table := strings.ToLower(other.Name); len(other.PK) == 1 && (table == name || table == name+"s" ||
			table == name+"es") {
			return FK{Column: c.Name, RefTable: other.Name, RefColumn: other.PK[0]}, true
		}
	}
	return FK{}, false
}

// maxRoles is how many rows of a table of roles are read.
const maxRoles = 100

// keyOfRole returns the key of the row that is called as a role, or "".
func keyOfRole(ctx context.Context, cfg Config, s Schema, fk FK, role string) string {
	table, ok := s.Table(fk.RefTable)
	if !ok || fk.RefColumn == "" {
		return ""
	}
	d := dialect{cfg.Engine}
	keys, names := map[string]string{}, []string{}
	for _, c := range table.Columns {
		if !titleColumn.MatchString(c.Name) || !isText(c) {
			continue
		}
		out, err := cfg.Runner.Query(ctx, fmt.Sprintf("SELECT %s, %s FROM %s ORDER BY 1 LIMIT %d",
			d.ident(fk.RefColumn), d.ident(c.Name), d.ident(fk.RefTable), maxRoles))
		if err != nil {
			continue
		}
		for _, row := range rows(out) {
			if _, seen := keys[row[len(row)-1]]; !seen && len(row) == 2 {
				keys[row[1]], names = row[0], append(names, row[1])
			}
		}
	}
	return keys[wordOf(names, role)]
}

// roleValue returns what a column keeps for the role of a user: the value of its list that says the same or, in a text,
// the word of the code of the application, else the name of the role; "" when it has another type or no value fits.
func roleValue(c Column, u User) string {
	if len(c.Enum) > 0 {
		return wordOf(c.Enum, u.Role)
	}
	for _, v := range []string{wordOf(u.Words, u.Role), u.Role} {
		if v != "" && isText(c) && (c.Len == 0 || len(v) <= c.Len) {
			return v
		}
	}
	return ""
}

func isText(c Column) bool {
	kind := strings.ToLower(c.Type)
	return strings.Contains(kind, "char") || strings.Contains(kind, "text")
}

// wordOf returns the first word that is a role, then the first one that names it in another way: ADMIN, ROLE_ADMIN or
// Administrator for admin. It is "" when there is none.
func wordOf(words []string, role string) string {
	plain := func(name string) string { return strings.TrimPrefix(strings.ToLower(strings.TrimSpace(name)), "role_") }
	role = plain(role)
	alike := []string{role}
	for _, names := range sameRoles {
		if slices.Contains(names, role) {
			alike = names
		}
	}
	other := ""
	for _, w := range words {
		if plain(w) == role && role != "" {
			return w
		}
		if other == "" && slices.Contains(alike, plain(w)) {
			other = w
		}
	}
	return other
}
