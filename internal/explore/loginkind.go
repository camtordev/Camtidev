package explore

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"unicode"
)

// Some logins ask who the user is besides the password: a list or a group of radio buttons with "Customer", "Airline
// Staff"... Each kind has its own users, so the credentials of a role are refused with any other (air-ticket-system).

// maxLoginKinds is how many kinds of user are tried for a role that none of them names.
const maxLoginKinds = 4

// kindControls returns the controls of the login with password pw that say the kind of the user.
func kindControls(elements []Element, pw int) []Element {
	var out []Element
	for _, e := range elements {
		if e.Form == elements[pw].Form && !e.Hidden && len(e.Options) > 1 && (e.Tag == "select" || e.Type == "radio") {
			out = append(out, e)
		}
	}
	return out
}

// kindsFor returns the choices to try for a role, in order; none when the login does not ask. The one that names the
// role is the only one: another could sign in a user of a different kind with the same credentials.
func (f loginForm) kindsFor(role string) []Fill {
	var out []Fill
	for _, e := range f.kinds {
		if e.Type == "radio" { // each button is an element, with its label
			if fill := (Fill{Selector: e.Selector, Choose: true}); sameKind(e.Name, role) {
				return []Fill{fill}
			} else if e.Field == f.kinds[0].Field {
				out = append(out, fill)
			}
			continue
		}
		for _, o := range e.Options {
			if fill := (Fill{Selector: e.Selector, Value: o}); sameKind(o, role) {
				return []Fill{fill}
			} else if e.Selector == f.kinds[0].Selector {
				out = append(out, fill)
			}
		}
	}
	return out[:min(len(out), maxLoginKinds)]
}

// sameKind reports whether a choice names a role: "Airline Staff" is airline_staff, and "Administrator" is admin.
func sameKind(choice, role string) bool {
	letters := func(s string) string {
		return strings.Map(func(c rune) rune {
			if unicode.IsLetter(c) || unicode.IsDigit(c) {
				return unicode.ToLower(c)
			}
			return -1
		}, s)
	}
	a, b := letters(choice), letters(role)
	const long = 4 // a shorter text is part of too many words
	return a != "" && a == b || min(len(a), len(b)) >= long && (strings.HasPrefix(a, b) || strings.HasPrefix(b, a))
}

// sendKinds submits the login of page as role with each kind of user, until one opens the session. It returns where
// the last one led and whether it did.
func (r *run) sendKinds(ctx context.Context, tab Tab, role Role, form *loginForm, page Page) (Page, bool, error) {
	kinds := form.kindsFor(role.Name)
	for try := 0; ; try++ {
		if try < len(kinds) {
			form.kind = kinds[try : try+1]
		}
		landing, err := r.sendLogin(ctx, tab, role, *form, page)
		if err != nil {
			return landing, false, err
		}
		if landing, err = r.lateLanding(ctx, tab, landing); err != nil {
			return landing, false, err
		}
		r.learnNames(r.data.pattern(pathOf(page.URL)), []Element{form.user, form.password}, credentials(*form, role),
			landing.Requests)
		in, err := r.opened(ctx, tab, landing, page)
		if err != nil || in || try+1 >= len(kinds) {
			return landing, in, err
		}
		again, err := r.open(ctx, tab, page.URL)
		if err != nil {
			return landing, false, fmt.Errorf("%w: visit login page: %w", ErrBrowser, err)
		}
		if next, ok := findLoginForm(again.Elements); ok {
			*form = next
		}
	}
}

// withKind adds the kind of the user to what a login is filled with, before the rest: choosing it may change the form.
func (f loginForm) withKind(fills []Fill) []Fill { return append(slices.Clone(f.kind), fills...) }
