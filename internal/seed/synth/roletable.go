package synth

import (
	"regexp"
	"slices"
	"strings"
)

// maxRoleNames is how many rows a table of roles takes at most from the code of the application.
const maxRoleNames = 10

var (
	// rolesTable matches the tables of the roles of the users, by their name alone.
	rolesTable = regexp.MustCompile(`(?i)^(?:(?:tbl|app|sys|auth|admin|user|account|security)_?)?(?:roles?|` +
		`user_?(?:types?|groups?|levels?)|account_?types?|tipos?_?(?:de_?)?usuarios?)$|^auth_group$`)
	// kindsTable matches the ones that may also be of something else: they count when the users point to them.
	kindsTable = regexp.MustCompile(`(?i)^(?:tbl_?)?(?:groups?|types?|levels?|tipos?|niveles?|perfil(?:es)?)$`)
)

// guardColumn is the one where the roles and the permissions of Laravel say for which way to sign in they are; web is
// the one of every project.
const (
	guardColumn = "guard_name"
	webGuard    = "web"
)

// isRoleTable reports whether a table keeps the roles that a user may have, with their names.
func isRoleTable(s Schema, t Table) bool {
	if !slices.ContainsFunc(t.Columns, isTitle) || len(t.PK) != 1 || column(t, passwordColumn) != nil {
		return false
	}
	return rolesTable.MatchString(t.Name) || kindsTable.MatchString(t.Name) &&
		slices.ContainsFunc(s.Tables, func(users Table) bool {
			return column(users, passwordColumn) != nil && slices.ContainsFunc(users.FKs, func(fk FK) bool {
				return fk.RefTable == t.Name
			})
		})
}

// isTitle reports whether a column of a table of roles has their name.
func isTitle(c Column) bool { return titleColumn.MatchString(c.Name) && isText(c) && len(c.Enum) == 0 }

// ofRoles returns the value of a column that decides about the roles in the row i, or "" for any other.
func (r *run) ofRoles(c Column, i int) string {
	switch {
	case c.Name == guardColumn && isText(c):
		return webGuard
	case i < len(r.titles) && isTitle(c):
		return r.titles[i]
	}
	return ""
}

// roleNames returns the names of the first rows of a table of roles: the ones of config.yml, as the code of the
// application writes them, and then the others of the code. It is nil for any other table.
func (r *run) roleNames(t *Table) []string {
	if len(r.cfg.Roles) == 0 || !isRoleTable(r.schema, *t) {
		return nil
	}
	var out []string
	add := func(name string) {
		fits := !slices.ContainsFunc(t.Columns, func(c Column) bool {
			return isTitle(c) && c.Len > 0 && len(name) > c.Len
		})
		if name != "" && fits && wordOf(out, name) == "" && len(out) < maxRoleNames {
			out = append(out, name)
		}
	}
	for _, role := range r.cfg.Roles {
		if word := wordOf(r.cfg.RoleWords, role); word != "" {
			add(word)
		}
		add(role)
	}
	for _, word := range r.cfg.RoleWords {
		add(word)
	}
	if len(out) == 1 { // not every user has the only role of config.yml
		add(map[bool]string{true: "usuario", false: "user"}[strings.HasPrefix(r.cfg.Lang, "es")])
	}
	return out
}
