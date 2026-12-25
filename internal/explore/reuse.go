package explore

import (
	"encoding/json"
	"slices"

	"github.com/camtordev/bunji/internal/model"
)

// The submissions of the forms take most of the time of an exploration. Two kinds of them teach nothing new, so they
// are not made (HU-EXP-03):
//
//   - A GET form, such as the search box of a layout, that is on many pages with the same address, hidden values and
//     fields. It writes nothing and the server cannot tell the pages apart, so what the first one proved is copied to
//     the others. A result shown on the page of the form is the exception: each page may show its own.
//   - The invalid and boundary values of a form that another role already sent from the same page. The role sends it
//     empty and, when it gets the same answer, then valid: that is what tells whether it may use the form.
//
// A form that writes is always sent again on another page, since a repeated value is what shows a unique rule. For the
// same reason no submission of one form is dropped for having the values of another.

// ReusedForm is a form whose submissions, or some of them, were taken from an equal form.
type ReusedForm struct {
	Role  string `json:"role"`
	Route string `json:"route"`
	// Form is the selector of the submit button.
	Form string `json:"form"`
	// FromRole and FromRoute are where the equal form was sent.
	FromRole  string `json:"fromRole"`
	FromRoute string `json:"fromRoute"`
	// Kinds are the submissions that were not repeated.
	Kinds []string `json:"kinds"`
}

// probedForm is a form already sent, with what its submissions proved.
type probedForm struct {
	form   form
	empty  ProbeRecord
	claims []model.Claim
	// elsewhere says that every submission ended on another page than the one of the form.
	elsewhere bool
	// failed says that some submission met an error of the server; email, that a known address probed the unique rule.
	failed, email bool
}

// formShape describes every control of a form as the user and the browser see it; two forms with the same shape ask
// for the same values.
func formShape(elements []Element, submit Element) string {
	shape := []Element{{Role: submit.Role, Name: submit.Name}}
	for _, e := range elements {
		if e.Form == submit.Form && e.isControl() {
			e.Selector, e.Form, e.Box, e.Message, e.Validation = "", "", nil, "", ""
			shape = append(shape, e)
		}
	}
	data, err := json.Marshal(shape)
	if err != nil {
		return ""
	}
	return string(data)
}

// samePage identifies a form of a page, whatever the role; sameQuery, a GET form of a role, whatever the page. They are
// empty for a form that cannot be compared.
func (f form) samePage() string {
	if f.shape == "" {
		return ""
	}
	return f.route + "\x1f" + f.shape
}

func (f form) sameQuery() string {
	if f.shape == "" || f.submit.Query == "" {
		return ""
	}
	return f.role + "\x1f" + f.submit.Query + "\x1f" + f.shape
}

// remember keeps what the submissions of f proved: the claims from the position since and the records from probes.
func (r *run) remember(f form, since, probes int) {
	records := r.report.Probes[probes:]
	if len(records) == 0 {
		return
	}
	screen := r.rec.screen(f.route).id
	p := probedForm{form: f, empty: records[0], claims: slices.Clone(r.rec.claims[since:]), email: len(r.emails) > 0,
		failed: slices.ContainsFunc(records, func(rec ProbeRecord) bool { return rec.Status >= 500 }),
		elsewhere: !slices.ContainsFunc(records, func(rec ProbeRecord) bool {
			return r.rec.states[rec.State].Screen == screen
		})}
	for _, key := range []string{f.samePage(), f.sameQuery()} {
		if _, ok := r.probed[key]; !ok && key != "" {
			r.probed[key] = p
		}
	}
}

// copyProbes gives f what an equal GET form of another page proved and reports whether there was one: the claims about
// its action and its fields and its transitions, with the evidence of the submissions that were made.
func (r *run) copyProbes(f form) bool {
	p, ok := r.probed[f.sameQuery()]
	if !ok || !p.elsewhere {
		return false
	}
	from, to := r.rec.screen(p.form.route).id, r.rec.screen(f.route).id
	subject := map[string]string{p.form.action: f.action}
	for _, e := range f.fields {
		subject[model.FieldID(from, e.Field)] = model.FieldID(to, e.Field)
		if name, ok := r.rec.sentNames[model.FieldID(from, e.Field)]; ok {
			r.rec.sentNames[model.FieldID(to, e.Field)] = name
		}
	}
	for _, c := range p.claims {
		if s, ok := subject[c.Subject]; ok {
			r.rec.claim(s, c.Predicate, c.Value, c.Evidence...)
		}
	}
	r.failed[f.action] = append(r.failed[f.action], r.failed[p.form.action]...)
	for _, id := range sortedKeys(r.rec.transitions) {
		t := r.rec.transitions[id]
		if t.From != p.form.state || t.Action != p.form.action {
			continue
		}
		t.From, t.Action = f.state, f.action
		t.ID = model.TransitionID(t.From, t.Action, t.To, t.Role)
		r.rec.transitions[t.ID] = t
	}
	r.reuse(f, p, probeKinds)
	return true
}

// sameAnswer reports whether another role sent f from the same page and its empty submission got the answer of rec. The
// values are sent again when they broke the server, to mark the action of this role too, or when an address to probe
// the unique rule is known only now.
func (r *run) sameAnswer(f form, rec ProbeRecord) (probedForm, bool) {
	p, ok := r.probed[f.samePage()]
	if !ok || p.form.role == f.role || p.failed || (!p.email && len(r.emails) > 0) ||
		p.empty.Status != rec.Status || p.empty.Accepted != rec.Accepted ||
		!slices.Equal(p.empty.Messages, rec.Messages) {
		return probedForm{}, false
	}
	return p, r.rec.states[p.empty.State].Screen == r.rec.states[rec.State].Screen
}

func (r *run) reuse(f form, p probedForm, kinds []probeKind) {
	out := ReusedForm{Role: f.role, Route: f.route, Form: f.submit.Selector, FromRole: p.form.role,
		FromRoute: p.form.route}
	for _, k := range kinds {
		out.Kinds = append(out.Kinds, string(k))
	}
	r.report.ReusedForms = append(r.report.ReusedForms, out)
}
