package synth

import (
	"regexp"
	"slices"
)

var (
	// accountState matches the state of an account in its own record.
	accountState = regexp.MustCompile(`(?i)^(?:account_?|user_?)?(?:status|state|estado)$`)
	// openState matches the states of an account that can be used.
	openState = regexp.MustCompile(`(?i)^(?:active|enabled|approved|verified|confirmed|activ[oa]|habilitad[oa]|` +
		`aprobad[oa]|verificad[oa])$`)
)

// openWord returns the word that a state gives to an account that can be used, or "" when c is no such state.
func openWord(c Column) string {
	if i := slices.IndexFunc(c.Enum, openState.MatchString); i >= 0 && accountState.MatchString(c.Name) {
		return c.Enum[i]
	}
	return ""
}

// Account returns the values that make a record with these columns the one of a test user who can sign in, by the name
// of the column, or nil when the record is not one of a user. The password goes as the application keeps it.
func Account(columns []Column, u User) map[string]any {
	t := Table{Columns: columns}
	login, password := loginColumn(t, u.Login), column(t, passwordColumn)
	if login == nil || password == nil {
		return nil
	}
	out := map[string]any{login.Name: u.Login, password.Name: u.Password}
	for _, c := range columns {
		switch {
		case adminColumn.MatchString(c.Name) && isFlag(c):
			out[c.Name] = adminRole.MatchString(u.Role)
		case activeColumn.MatchString(c.Name) && isFlag(c):
			out[c.Name] = true
		case openWord(c) != "":
			out[c.Name] = openWord(c)
		case roleColumn.MatchString(c.Name):
			if role := roleValue(c, u); role != "" {
				out[c.Name] = role
			}
		}
	}
	return out
}
