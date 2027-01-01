package explore

import (
	"regexp"
	"slices"
	"strings"

	"github.com/camtordev/bunji/internal/model"
)

// logoutName matches the submit buttons that end the session; their forms are never probed.
var logoutName = regexp.MustCompile(`(?i)salir|cerrar sesi|logout|log out|sign out`)

// form is a form found on a page: its controls that take a value and its submit button (HU-EXP-03).
type form struct {
	role, route, path, state string
	// action is the submit action of the model.
	action string
	submit Element
	fields []Element
	// choices are the controls that take no text and that the form may need to be accepted (formChoices).
	choices []Element
	files   []Element // files are its inputs of a file, in a run to learn from forms.
	// shape describes all its controls, to find an equal form (reuse.go).
	shape string
	// opener is the control that opens the window with the form, or "" for a form that the page shows (windowforms.go).
	opener string
	// empty are the messages of its empty submission (repair.go).
	empty []ProbeMessage
}

// key identifies a form for one role.
func (f form) key() string { return f.role + "\x1f" + f.route + "\x1f" + f.submit.Selector }

// landmarks matches the parts of a page that are around its content.
var landmarks = regexp.MustCompile(`(?:^|> )(nav|header|footer|aside)\b`)

// landmark returns the part of the page where a control is, or "" for its content. Without a <form>, only the place
// says which controls a button sends, and one of the bar sends none of the content: inventory-management-system spent
// its time in the three buttons of its bar, on every page.
func landmark(e Element) string {
	if m := landmarks.FindStringSubmatch(e.Selector); m != nil {
		return m[1]
	}
	return ""
}

// rowKey is the same for the form of each record of a list, which differ in their numbers and their values: one says
// what all ask for. hotel-django had one in each row of its stock, and sending them all took the whole time of the
// run.
func (f form) rowKey() string {
	key := []string{"row", f.role, f.route, digits.ReplaceAllString(f.submit.Name, ""),
		digits.ReplaceAllString(f.submit.Selector, "")}
	for _, e := range f.fields {
		key = append(key, digits.ReplaceAllString(e.Field, ""), e.Type, digits.ReplaceAllString(e.Sends, ""))
	}
	return strings.Join(key, "\x1f")
}

// collectForms records the forms of a page state for the probe phase. A login form, a form whose
// submit is destructive or ends the session, and a form without fields are left alone: destructive
// actions have their own handling (HU-EXP-04). A button outside any <form> counts as the submit of the
// controls of the page that are outside any <form> too, the way a script-driven form is written.
func (r *run) collectForms(role string, it item, state string, page Page) {
	if !r.sends(role, it.route, page) {
		return
	}
	ordinals := map[[2]string]int{}
	for _, e := range page.Elements {
		k := [2]string{e.Role, e.Name}
		ord := ordinals[k]
		ordinals[k] = ord + 1
		if !e.isSubmit() || e.isLoose() && !e.sendsLoose() || logoutName.MatchString(e.Name) {
			continue
		}
		act := r.rec.action(model.ElementID(state, e.Role, e.Name, ord), e)
		if r.rec.actions[act].Destructive {
			continue
		}
		f := form{role: role, route: it.route, path: pathOf(page.URL), state: state, action: act, submit: e,
			fields: formFields(page.Elements, e.Form), choices: formChoices(page.Elements, e.Form),
			shape: formShape(page.Elements, e), files: r.filesOf(page.Elements, e.Form)}
		if own, _, _ := strings.Cut(it.path, "?"); f.path == "" || f.path == own {
			f.path = it.path // with the record that it shows
		}
		if e.isLoose() {
			f.fields = slices.DeleteFunc(f.fields, func(x Element) bool { return landmark(x) != landmark(e) })
		}
		if !r.teaches(f) {
			continue
		}
		r.formSeen[f.key()], r.formSeen[f.rowKey()] = true, true
		r.forms = append(r.forms, f)
	}
}

// sendsLoose reports whether a control outside any form can be the one that sends the others: a button that does not
// say that it opens a window or a menu.
func (e Element) sendsLoose() bool { return e.Tag == "button" && e.Popup == "" }

// formFields returns the controls of the form with selector sel that a probe can fill: checkboxes,
// radio buttons and file inputs are left as they are. With an empty sel it returns the controls that are outside
// any form.
func formFields(elements []Element, sel string) []Element {
	var out []Element
	for _, e := range elements {
		if e.Form != sel || !e.isControl() || e.Field == "" || e.Hidden {
			continue
		}
		if slices.Contains([]string{"checkbox", "radio", "file"}, e.Type) {
			continue
		}
		out = append(out, e)
	}
	return out
}

// formChoices returns the controls of the form with selector sel that a valid submission needs and that take no text:
// one radio button of each group, and the boxes and the files that are required. Without them the application refuses
// the valid values of all the others.
func formChoices(elements []Element, sel string) []Element {
	var out []Element
	for _, e := range elements {
		needed := e.Type == "radio" || e.Required && (e.Type == "checkbox" || e.Type == "file")
		if e.Form != sel || !needed || e.Selector == "" || e.Hidden && e.Type != "file" {
			continue
		}
		same := func(x Element) bool { return x.Type == e.Type && x.Field == e.Field }
		if e.Type == "radio" && slices.ContainsFunc(out, same) {
			continue
		}
		out = append(out, e)
	}
	return out
}
