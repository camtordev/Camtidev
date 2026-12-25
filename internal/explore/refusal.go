package explore

import (
	"regexp"
	"slices"

	"github.com/camtordev/bunji/internal/model"
)

// fieldName matches the name of a field in the answer of a server; the tokens of the forms are not fields of anybody.
var (
	fieldName = regexp.MustCompile(`^[A-Za-z][\w-]{0,60}$`)
	ownToken  = regexp.MustCompile(`(?i)token|csrf|captcha`)
)

// refusals adds to the messages of a page the ones that the server answered to the script that sent the form. A field
// that the form asks for and the page has no usual control for, as a list or an editor made by a library, becomes a
// field of the screen: the server says that it is one (super-blog).
func (r *run) refusals(f form, after Page, msgs []ProbeMessage, expect map[string]ruleProbe) []ProbeMessage {
	screen := r.rec.screen(f.route).id
	for _, s := range refusedIn(after) {
		field := r.fieldCalled(screen, f, s.Name)
		if slices.ContainsFunc(msgs, func(m ProbeMessage) bool { return m.Field == field }) {
			continue
		}
		named := rulesIn(s.Value)
		filled := slices.ContainsFunc(f.fields, func(e Element) bool { return e.Field == field })
		if !filled && len(named) == 0 {
			expect[field] = ruleProbe{kind: model.RuleRequired} // no probe fills it, so what it lacks is a value
		}
		m := ProbeMessage{Field: field, Text: s.Value}
		if rp, ok := expect[field]; ok {
			m.Rule = string(rp.kind)
		} else if len(named) > 0 {
			m.Rule = string(named[0].kind)
		}
		msgs = append(msgs, m)
		if id := model.FieldID(screen, field); r.rec.fields[id].ID == "" {
			r.rec.fields[id] = model.Field{ID: id, Screen: screen, Name: field}
		}
	}
	return msgs
}

// refusedIn returns the errors of fields that the answers of the system had, each with the plain name of its field.
func refusedIn(p Page) []Sent {
	var out []Sent
	for _, q := range p.Requests {
		if q.Refused == nil || isExternal(q.URL) {
			continue
		}
		for _, s := range q.Refused.Sent {
			if s.Name = s.lastName(); fieldName.MatchString(s.Name) && !ownToken.MatchString(s.Name) {
				out = append(out, s)
			}
		}
	}
	return out
}

// fieldCalled returns the field of f that the server calls name, or name when the page shows none.
func (r *run) fieldCalled(screen string, f form, name string) string {
	for _, e := range f.fields {
		if letters((Sent{Name: e.Field}).lastName()) == letters(name) ||
			r.rec.sentNames[model.FieldID(screen, e.Field)] == name {
			return e.Field
		}
	}
	return name
}
