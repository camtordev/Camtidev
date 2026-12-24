package explore

import (
	"maps"
	"regexp"
	"slices"
	"strings"
)

// emailPattern finds the email addresses an application shows; one of them probes the unique rule of email fields.
var emailPattern = regexp.MustCompile(`[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}`)

// noteEmails keeps the first email address, in order, that a route shows; the logins of the roles are left out, since
// they are users, not records of the forms.
func (r *run) noteEmails(route string, p Page) {
	for _, text := range p.Text {
		for _, m := range emailPattern.FindAllString(text, -1) {
			if slices.ContainsFunc(r.roles, func(role Role) bool { return strings.EqualFold(role.Login, m) }) {
				continue
			}
			if old := r.emails[route]; old == "" || m < old {
				r.emails[route] = m
			}
		}
	}
}

// takenEmail returns an address that a record like the ones of the form at route already has, or "": the one shown by
// the closest route. The address of a user is free for a customer, and proves nothing there.
func (r *run) takenEmail(route string) string {
	best, closest := "", -1
	for _, other := range sortedKeys(r.emails) {
		email := r.emails[other]
		if n := sharedSegments(route, other); n > closest || (n == closest && email < best) {
			best, closest = email, n
		}
	}
	return best
}

func sharedSegments(a, b string) int {
	x, y := strings.Split(strings.Trim(a, "/"), "/"), strings.Split(strings.Trim(b, "/"), "/")
	n := 0
	for n < len(x) && n < len(y) && x[n] == y[n] {
		n++
	}
	return n
}

// unsent returns the values with another address where a form that the server accepted before already sent the same
// one: the record that it made has it now, and an answer about that says nothing of the form.
func (r *run) unsent(f form, values map[string]string) map[string]string {
	out := maps.Clone(values)
	for _, e := range f.fields {
		for e.Type == "email" && r.sent[out[e.Field]] {
			user, host, _ := strings.Cut(out[e.Field], "@")
			out[e.Field] = user + "2@" + host
		}
	}
	return out
}

// noteSent keeps the addresses that the server accepted.
func (r *run) noteSent(f form, values map[string]string) {
	for _, e := range f.fields {
		if e.Type == "email" && values[e.Field] != "" {
			r.sent[values[e.Field]] = true
		}
	}
}
