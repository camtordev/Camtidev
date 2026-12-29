package explore

import (
	"regexp"
	"slices"
	"strings"
)

// maxComplaint is the length of the longest text that is read as an error: a longer one is content.
const maxComplaint = 200

// namesOf returns what a message may call the field e: its label, and its name in words.
func namesOf(e Element) []string {
	field := e.Field
	if i := strings.LastIndex(strings.TrimSuffix(field, "]"), "["); i >= 0 {
		field = strings.TrimSuffix(field[i+1:], "]") // user[first_name]
	}
	field = camel.ReplaceAllString(field, "$1 $2") // firstName
	return []string{strings.ToLower(strings.TrimSpace(strings.TrimRight(e.Name, " :*"))),
		strings.ToLower(strings.NewReplacer("_", " ", "-", " ").Replace(field))}
}

var camel = regexp.MustCompile(`([a-z\d])([A-Z])`)

// aPassword is how a message calls the password of a form, whatever the name of its field.
var aPassword = regexp.MustCompile(`(?i)^(?:the |your |la |tu |su )?(?:new |nueva )?` +
	`(?:passwords?|contraseñas?|claves?)\b`)

// listedMessage returns the error of the list above or below a form, as Rails ("Email has already been taken") and
// Laravel ("The email field is required") show it, that starts with the name of the field e; "" when there is none.
func listedMessage(e Element, texts []string) string {
	names := namesOf(e)
	for _, t := range texts {
		low := strings.ToLower(strings.TrimSpace(t))
		if len(low) > maxComplaint || !errorCue.MatchString(low) {
			continue
		}
		named := fieldLead.ReplaceAllString(low, "")
		for _, n := range names {
			if n != "" && (strings.HasPrefix(low, n+" ") || strings.HasPrefix(named, n+" ")) {
				return strings.TrimSpace(t)
			}
		}
	}
	return ""
}

// namedOnce returns, by field, the errors that a page shows apart from its form and that say which rule failed and name
// a single field of it, wherever: "This username is already taken", "No account with that email exists". The answer has
// status 200, and without this it looked as if the server had accepted even an empty form (voting-app-node,
// Martoquinz_Bank_web).
func namedOnce(elements []Element, f form, texts []string) map[string]string {
	out := map[string]string{}
	for _, t := range texts {
		low := strings.ToLower(strings.TrimSpace(t))
		if !saysRule(low) {
			continue
		}
		var fields []string
		for _, e := range elements {
			if e.Field == "" || slices.Contains(fields, e.Field) || !slices.ContainsFunc(f.fields, sameField(e)) {
				continue
			}
			if slices.ContainsFunc(namesOf(e), func(n string) bool { return hasWords(low, n) }) {
				fields = append(fields, e.Field)
			}
		}
		if len(fields) == 0 && aPassword.MatchString(low) {
			fields = newPassword(f)
		}
		if len(fields) == 1 && out[fields[0]] == "" {
			out[fields[0]] = strings.TrimSpace(t)
		}
	}
	return out
}

// saysRule reports whether a text is an error that says which rule failed.
func saysRule(low string) bool {
	return len(low) <= maxComplaint && errorCue.MatchString(low) &&
		(len(rulesIn(low)) > 0 || matchMessage.MatchString(low) && aPassword.MatchString(low))
}

// newPassword returns the field of the password that a form sets: the first one that is not the current one.
func newPassword(f form) []string {
	for _, e := range f.fields {
		if e.isPassword() && !e.asksCurrent() {
			return []string{e.Field}
		}
	}
	return nil
}

// hasWords reports whether text has the words of name, whole.
func hasWords(text, name string) bool {
	return len(name) > 2 &&
		regexp.MustCompile(`(?:^|[^\pL\d])`+regexp.QuoteMeta(name)+`(?:$|[^\pL\d])`).MatchString(text)
}
