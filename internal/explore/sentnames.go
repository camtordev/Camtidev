package explore

import (
	"net/http"
	"slices"
	"strings"
	"unicode"

	"github.com/camtordev/bunji/internal/model"
)

// The controls of an interface made with React, Vue or Angular often have no name attribute, and the name taken from
// their label is only a guess: "First name" is first_name, while the application calls it firstName. The request of the
// form tells the real one, next to the value that the exploration wrote.

// Body is what a request sent. It only serves to know how the application calls its fields and is never written.
type Body struct{ Sent []Sent }

// Sent is one value of a body with its name.
type Sent struct{ Name, Value string }

// lastName is the name of a value without the ones around it: user[email] and user.email are email.
func (s Sent) lastName() string {
	parts := strings.FieldsFunc(s.Name, func(c rune) bool { return c == '[' || c == ']' || c == '.' })
	if len(parts) == 0 {
		return ""
	}
	return parts[len(parts)-1]
}

// learnNames keeps the names with which a request sent the values of the fields that the page left without a name.
func (r *run) learnNames(route string, fields []Element, fills []Fill, reqs []Request) {
	screen := r.rec.screen(route).id
	for _, q := range reqs {
		if q.Body == nil || q.Method == http.MethodGet || isExternal(q.URL) {
			continue
		}
		for guess, name := range sentAs(fields, fills, q.Body.Sent) {
			id := model.FieldID(screen, guess)
			if _, known := r.rec.sentNames[id]; !known {
				r.rec.sentNames[id] = name
			}
		}
	}
}

// sentAs returns, by the guessed name of a field, the one with which its value was sent. Two fields with one value,
// such as a password and its confirmation, are told apart by their names; when that is not enough nothing is said.
func sentAs(fields []Element, fills []Fill, sent []Sent) map[string]string {
	guesses, names := map[string][]string{}, map[string][]string{}
	for _, f := range fills {
		i := slices.IndexFunc(fields, func(e Element) bool { return e.Selector == f.Selector })
		if i >= 0 && fields[i].Field != "" && f.Value != "" {
			guesses[f.Value] = append(guesses[f.Value], fields[i].Field)
		}
	}
	for _, s := range sent {
		if name := s.lastName(); name != "" && !slices.Contains(names[s.Value], name) {
			names[s.Value] = append(names[s.Value], name)
		}
	}
	out := map[string]string{}
	for value, fieldsOf := range guesses {
		free := slices.Clone(names[value])
		left := slices.DeleteFunc(slices.Clone(fieldsOf), func(guess string) bool {
			i := slices.IndexFunc(free, func(name string) bool { return letters(name) == letters(guess) })
			if i < 0 {
				return false
			}
			out[guess] = free[i]
			free = slices.Delete(free, i, i+1)
			return true
		})
		if len(left) == 1 && len(free) == 1 {
			out[left[0]] = free[0]
		}
	}
	for _, e := range fields {
		if !e.Guessed || out[e.Field] == e.Field {
			delete(out, e.Field)
		}
	}
	return out
}

// letters is a name without its case and its separators: firstName, first_name and first-name are the same.
func letters(name string) string {
	return strings.Map(func(c rune) rune {
		if unicode.IsLetter(c) || unicode.IsDigit(c) {
			return unicode.ToLower(c)
		}
		return -1
	}, name)
}

// renameFields gives the fields their real names, with everything that was said about them.
func (r *recorder) renameFields() {
	if len(r.sentNames) == 0 {
		return
	}
	ids := map[string]string{}
	for _, id := range sortedKeys(r.sentNames) {
		f, ok := r.fields[id]
		if !ok {
			continue
		}
		delete(r.fields, id)
		f.Name = r.sentNames[id]
		f.ID = model.FieldID(f.Screen, f.Name)
		if _, there := r.fields[f.ID]; !there {
			r.fields[f.ID] = f
		}
		ids[id] = f.ID
	}
	for i, c := range r.claims {
		to, renamed := ids[c.Subject]
		if renamed {
			r.claims[i].Subject = to
		}
		if other, ok := strings.CutPrefix(c.Value, "equalTo:"); ok {
			screen := r.fields[r.claims[i].Subject].Screen
			if name := r.sentNames[model.FieldID(screen, other)]; name != "" {
				r.claims[i].Value = "equalTo:" + name
			}
		}
	}
}
