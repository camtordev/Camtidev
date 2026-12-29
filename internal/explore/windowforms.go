package explore

import (
	"slices"

	"github.com/camtordev/bunji/internal/model"
)

// Most management systems create and edit their records in a window that a button of the list opens, so those forms are
// on no page of their own (ordering).

// collectWindowForms records the forms that a click showed, for the probe phase: in tells who opened it, where and with
// which control. The controls that were already on the page before the click are not of the window.
func (r *run) collectWindowForms(in form, before, after Page) {
	ordinals := map[[2]string]int{}
	for _, e := range after.Elements {
		k := [2]string{e.Role, e.Name}
		ord := ordinals[k]
		ordinals[k] = ord + 1
		if !e.isSubmit() || e.isLoose() && !e.sendsLoose() || logoutName.MatchString(e.Name) || on(before, e) {
			continue
		}
		f := in
		f.submit, f.shape = e, ""
		f.fields = slices.DeleteFunc(formFields(after.Elements, e.Form), func(x Element) bool { return on(before, x) })
		if len(f.fields) == 0 || r.formSeen[f.key()] || r.formSeen[f.rowKey()] ||
			f.risksSession() && !r.canUndo(f.role, f.route) {
			continue
		}
		f.action = r.rec.action(model.ElementID(in.state, e.Role, e.Name, ord), e)
		if r.rec.actions[f.action].Destructive {
			continue
		}
		r.formSeen[f.key()], r.formSeen[f.rowKey()] = true, true
		r.forms = append(r.forms, f)
	}
}

// on reports whether the page has the element.
func on(p Page, e Element) bool {
	return slices.ContainsFunc(p.Elements, func(x Element) bool { return x.Selector == e.Selector && x.Tag == e.Tag })
}

// risksSession reports whether sending the form could change the password of who sends it or open another session: one
// with a password, unless a role with a session writes in it the data of somebody else, as when it creates a user.
func (f form) risksSession() bool {
	if !(Page{Elements: f.fields}).hasPassword() {
		return false
	}
	others := slices.DeleteFunc(slices.Clone(f.fields), Element.isPassword)
	return f.role == AnonymousRole || len(others) < 2
}
