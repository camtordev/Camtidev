package synth

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// User is a test user to put in the table of the users of an application.
type User struct {
	Login, Password, Role string
	// Words are the texts that the code of the application compares a role with, the most used first.
	Words []string
	// Spellings are the ways in which that code writes this role, in any place: ROLE_ADMIN for admin.
	Spellings []string
	// Model is the class of the users in Laravel, that its tables between users and roles name; "" in the others.
	Model string
}

var (
	userTable = regexp.MustCompile(`(?i)^(tbl_?|app_?)?(users?|accounts?|members?|usuarios?|cuentas?|admins?|` +
		`customers?|clientes?|login)$`)
	mailColumn     = regexp.MustCompile(`(?i)^(user_?)?(e?-?mail|correo)(_?address)?$`)
	nameColumn     = regexp.MustCompile(`(?i)^(user_?name|user|login|usuario|nick(name)?)$`)
	passwordColumn = regexp.MustCompile(`(?i)^(user_?)?(password|passwd|pass|pwd|hash|password_?(?:hash|digest)|` +
		`hashed_?password|encrypted_?password|clave|contrase(ñ|n)a)$`)
	adminColumn  = regexp.MustCompile(`(?i)^(is_?)?(admin|administrator|staff|superuser)$`)
	activeColumn = regexp.MustCompile(`(?i)^(?:is_?|has_?)?(?:e?_?mail_?|account_?|user_?)?(?:active|activated|` +
		`verified|confirmed|enabled|approved|activo|verificado|confirmado|aprobado)$`)
	customers = regexp.MustCompile(`customer|cliente`)
	adminRole = regexp.MustCompile(`(?i)admin|staff|super|root`)
)

// TakeUser gives one of the generated rows of the table of the users to a test user, the one at position at, and
// returns the name of that table: the rest of the row already follows the rules of the database. The password goes as
// the application keeps it. It returns "" when no table that Run filled looks like the one of the users.
func TakeUser(ctx context.Context, cfg Config, filled []TableReport, u User, at int) (string, error) {
	schema, err := Introspect(ctx, cfg.Runner, cfg.Engine, cfg.Database)
	if err != nil {
		return "", err
	}
	users := usersOf(schema, u.Role)
	for _, t := range byRole(schema.Tables, u.Role) {
		login, password := loginColumn(t, u.Login), column(t, passwordColumn)
		if !users(t.Name) || !canTake(schema, filled, t, login, password, u, at) {
			continue
		}
		if err := takeRow(ctx, cfg, schema, t, login.Name, password.Name, u, at); err != nil {
			return "", fmt.Errorf("synth: user %s: %w", u.Login, err)
		}
		return t.Name, nil
	}
	if table, err := takeAccount(ctx, cfg, schema, filled, u, at); table != "" || err != nil {
		return table, err
	}
	return addUser(ctx, cfg, schema, u)
}

// canTake reports whether a generated row of t can be the one of the test user.
func canTake(s Schema, filled []TableReport, t Table, login, password *Column, u User, at int) bool {
	generated := slices.ContainsFunc(filled, func(r TableReport) bool {
		return r.Name == t.Name && !r.Skipped && r.Rows > at
	})
	switch {
	case login == nil || password == nil || !generated || len(t.PK) != 1:
		return false
	case login.Name == t.PK[0] && referenced(s, t):
		return false // other rows point to its login, as the authorities of Spring Security: addUser adds a new one
	}
	return password.Len == 0 || len(u.Password) <= password.Len // else the application keeps it in another way
}

// usersIn returns which tables are the ones of the users: the ones called so or, when none of them has an address and a
// password, any other that has both (courier keeps them in "registation").
func usersIn(s Schema) func(table string) bool {
	signsIn := func(t Table) bool { return column(t, mailColumn) != nil && column(t, passwordColumn) != nil }
	for _, t := range s.Tables {
		if named := namesUsers(t.Name); named && (signsIn(t) || column(t, nameColumn) != nil &&
			column(t, passwordColumn) != nil) {
			return namesUsers
		}
	}
	return func(table string) bool {
		t, ok := s.Table(table)
		return ok && !strings.HasPrefix(table, "auth_") && signsIn(*t)
	}
}

// usersOf is usersIn for a role: a table that is called as it and has its own password is of users too, whatever the
// others are. Many systems keep each kind of user in its own table and sign it in with its own code.
func usersOf(s Schema, role string) func(table string) bool {
	users, name := usersIn(s), strings.ToLower(role)
	return func(table string) bool {
		t, ok := s.Table(table)
		own := ok && name != "" && strings.TrimSuffix(strings.ToLower(table), "s") == strings.TrimSuffix(name, "s") &&
			column(*t, passwordColumn) != nil && loginColumn(*t, "") != nil
		return own || users(table)
	}
}

// namesUsers reports whether a table is called as one of users, also with the name of its application before, as Django
// does (main_user). The one of the framework itself has its own command.
func namesUsers(table string) bool {
	if userTable.MatchString(table) {
		return true
	}
	i := strings.IndexByte(table, '_')
	return i > 0 && !strings.HasPrefix(table, "auth_") && userTable.MatchString(table[i+1:])
}

// byRole puts first the tables that are called as a role: with one for the administrators and another for the
// customers, a user of the wrong one cannot sign in. The ones of the administrators are the last for any other role.
func byRole(tables []Table, role string) []Table {
	place := func(t Table) int {
		name := strings.ToLower(t.Name)
		switch admins := adminRole.MatchString(name); {
		case role != "" && strings.Contains(name, strings.ToLower(role)), admins && adminRole.MatchString(role):
			return 0
		case admins:
			return 3
		case customers.MatchString(name):
			return 2
		}
		return 1
	}
	return slices.SortedStableFunc(slices.Values(tables), func(a, b Table) int { return place(a) - place(b) })
}

func takeRow(ctx context.Context, cfg Config, s Schema, t Table, login, password string, u User,
	at int) error {
	d := dialect{cfg.Engine}
	there := fmt.Sprintf("SELECT COUNT(*) FROM %s WHERE %s=%s", d.ident(t.Name), d.ident(login), d.literal(u.Login))
	if out, err := cfg.Runner.Query(ctx, there); err != nil || strings.TrimSpace(out) != "0" {
		return err // somebody created it before
	}
	key := d.ident(t.PK[0])
	id, err := cfg.Runner.Query(ctx, fmt.Sprintf("SELECT %s FROM %s ORDER BY %s LIMIT 1 OFFSET %d", key,
		d.ident(t.Name), key, at))
	if err != nil {
		return err
	}
	return writeUser(ctx, cfg, s, t, login, password, u, strings.TrimSpace(id))
}

// writeUser makes the row with a key the one of a test user.
func writeUser(ctx context.Context, cfg Config, s Schema, t Table, login, password string, u User, id string) error {
	d := dialect{cfg.Engine}
	sets := []string{d.ident(login) + "=" + d.literal(u.Login), d.ident(password) + "=" + d.literal(u.Password)}
	admin := adminRole.MatchString(u.Role)
	for _, c := range t.Columns {
		switch {
		case adminColumn.MatchString(c.Name) && isFlag(c):
			sets = append(sets, d.ident(c.Name)+"="+d.boolean(admin))
		case activeColumn.MatchString(c.Name) && isFlag(c):
			sets = append(sets, d.ident(c.Name)+"="+d.boolean(true))
		}
	}
	update := func(sets []string) error {
		_, err := cfg.Runner.Query(ctx, fmt.Sprintf("UPDATE %s SET %s WHERE %s=%s", d.ident(t.Name),
			strings.Join(sets, ", "), d.ident(t.PK[0]), d.literal(id)))
		return err
	}
	role := roleSets(ctx, cfg, s, t, u)
	err := update(slices.Concat(sets, role))
	if err != nil && len(role) > 0 {
		return update(sets) // a user with another role is better than none
	}
	return err
}

// loginColumn returns the column that a login is compared with: the address of mail when it is one, else the name or
// the code of the user.
func loginColumn(t Table, login string) *Column {
	mail := strings.Contains(login, "@")
	if mail {
		if c := column(t, mailColumn); c != nil {
			return c
		}
	}
	if c := column(t, nameColumn); c != nil {
		return c
	}
	if c := codeColumn(t); c != nil && !mail {
		return c
	}
	return column(t, mailColumn)
}

// codeColumn returns the only text, besides the address of mail and the telephone, that no two rows share: where
// people sign in with a document or a code, it is the one (srmXhealthsync). With several, it is the only one called
// as a login.
func codeColumn(t Table) *Column {
	var found, named []*Column
	for i, c := range t.Columns {
		kind, _ := kindOf(c)
		single := slices.ContainsFunc(t.Uniques, func(cols []string) bool {
			return slices.Equal(cols, []string{c.Name})
		})
		other := slices.Contains([]string{"email", "phone", "slug", "url", "uuid"}, kind)
		if !single || other || !isText(c) || slices.Contains(t.PK, c.Name) {
			continue
		}
		found = append(found, &t.Columns[i])
		if codeName.MatchString(c.Name) {
			named = append(named, &t.Columns[i])
		}
	}
	for _, some := range [][]*Column{found, named} {
		if len(some) == 1 {
			return some[0]
		}
	}
	return nil
}

// codeName matches the names of a code to sign in: userId, idToLogin, login_code.
var codeName = regexp.MustCompile(`(?i)user|login|usuario`)

func column(t Table, name *regexp.Regexp) *Column {
	i := slices.IndexFunc(t.Columns, func(c Column) bool { return name.MatchString(c.Name) })
	if i < 0 {
		return nil
	}
	return &t.Columns[i]
}

// isFlag reports whether a column says yes or no. MySQL keeps a boolean as a tinyint.
func isFlag(c Column) bool {
	return slices.Contains([]string{"tinyint", "bool", "boolean", "bit"}, strings.ToLower(c.Type))
}

// referenced reports whether a table of s points to the key of t.
func referenced(s Schema, t Table) bool {
	return slices.ContainsFunc(s.Tables, func(o Table) bool {
		return slices.ContainsFunc(o.FKs, func(fk FK) bool { return fk.RefTable == t.Name && fk.RefColumn == t.PK[0] })
	})
}
