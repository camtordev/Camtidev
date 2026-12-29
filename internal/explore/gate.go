package explore

import (
	"cmp"
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// A gate is a page that stands in front of all the others until something is done in it: the installer of the
// application, a first password to change, some terms to accept or a company to choose. It is found by what it does and
// not by its name: whatever address is opened, the browser ends in it, and none of its links leads anywhere else.

const (
	// gateProbes is how many addresses are opened to find a gate, and minDiverted how many of them it must divert.
	gateProbes, minDiverted = 6, 3
	// maxGateSteps bounds the steps through a gate.
	maxGateSteps = 30
)

// leavesSession matches what ends the session, which is no way through a gate.
var leavesSession = regexp.MustCompile(`(?i)log ?-?out|sign ?-?out|cerrar sesi|salir`)

// Connection is the database of the application, for the installers that ask for it.
type Connection struct{ Host, Port, Name, User, Password string }

// family returns the first part of a route, which the pages of a gate share: "/install/step/2" is of "/install".
func family(route string) string {
	first, _, _ := strings.Cut(strings.TrimPrefix(route, "/"), "/")
	return "/" + first
}

// gateProbe returns addresses of the application of different parts, the start page first.
func (r *run) gateProbe() []string {
	out, families := []string{"/"}, map[string]bool{"/": true}
	for _, fresh := range []bool{true, false} { // one of each part, then more of the same
		for _, p := range r.in.Routes {
			if len(out) >= gateProbes {
				return out
			}
			if strings.Contains(p, "{") || slices.Contains(out, p) || endsSession.MatchString(p) ||
				excluded(r.in.Exclude, p) || fresh && families[family(p)] {
				continue
			}
			families[family(p)] = true
			out = append(out, p)
		}
	}
	return out
}

// gate returns the page of the gate that tab finds, and whether there is one.
func (r *run) gate(ctx context.Context, tab Tab) (Page, bool, error) {
	var found Page
	diverted := 0
	probe := r.gateProbe()
	for i := 0; i < len(probe); i++ {
		page, err := r.open(ctx, tab, r.base.String()+probe[i])
		if err != nil {
			return Page{}, false, fmt.Errorf("%w: look for a gate: %w", ErrBrowser, err)
		}
		at := family(r.data.pattern(pathOf(page.URL)))
		switch {
		case page.TimedOut || page.Status >= 400:
			continue
		case at == "/" || !r.sameHost(page.URL):
			return Page{}, false, nil
		case diverted > 0 && at != family(r.data.pattern(pathOf(found.URL))):
			return Page{}, false, nil // two addresses end in different pages
		case at == family(probe[i]):
			continue // it may be a page of the gate itself
		}
		if diverted++; diverted == 1 {
			found = page
			probe = append(probe, r.waysOut(page, at)...)
		}
	}
	if form, ok := findLoginForm(found.Elements); ok && !onlySignsUp(found.Elements) && form.submit.Selector != "" {
		return Page{}, false, nil // a login is the door of the users, not a gate
	}
	return found, diverted >= minDiverted, nil
}

// sameHost reports whether an address is of the application.
func (r *run) sameHost(address string) bool {
	u, err := r.base.Parse(address)
	return err == nil && u.Host == r.base.Host
}

// waysOut returns up to three links of a page that lead out of its part of the application.
func (r *run) waysOut(page Page, part string) []string {
	var out []string
	for _, e := range page.Elements {
		p := pathOf(e.Href)
		if len(out) < 3 && e.isLink() && r.sameHost(e.Href) && family(p) != part && p != "/" &&
			!leavesSession.MatchString(e.Name+" "+p) && !excluded(r.in.Exclude, p) {
			out = append(out, p)
		}
	}
	return out
}

// passGate goes through the gate that tab finds, as a person would: it fills what each page asks for and goes on,
// until the other pages open. It returns the address of the gate, or "" without one, and whether it is passed.
func (r *run) passGate(ctx context.Context, tab Tab, admin Role) (string, bool, error) {
	page, ok, err := r.gate(ctx, tab)
	if err != nil || !ok {
		return "", false, err
	}
	at := r.data.pattern(pathOf(page.URL))
	tried := map[string]bool{}
	for range maxGateSteps {
		next, moved, err := r.gateStep(ctx, tab, admin, page, family(at), tried)
		if err != nil {
			return at, false, err
		}
		if !moved {
			break
		}
		r.c.deps.Logger.InfoContext(ctx, "step through the gate", "from", pathOf(page.URL), "to", pathOf(next.URL),
			"status", next.Status)
		page = next
		if family(r.data.pattern(pathOf(page.URL))) != family(at) {
			break
		}
	}
	_, still, err := r.gate(ctx, tab)
	return at, !still, err
}

// gateStep does the first thing of page that was not done yet and leads to a page that was not seen, and returns that
// page. A button that goes back or that only shows something is no progress, whatever it is called: when nothing else
// is left, the search goes on from the page where it led.
func (r *run) gateStep(ctx context.Context, tab Tab, admin Role, page Page, part string,
	tried map[string]bool) (Page, bool, error) {
	state := gateState(page)
	tried[state], tried[pathOf(page.URL)] = true, true
	var known *Page
	for _, way := range r.gateWays(page, admin, part) {
		if key := state + "\x00" + way.name; tried[key] {
			continue
		} else {
			tried[key] = true
		}
		next, err := way.take(ctx, tab)
		if err != nil {
			return page, false, fmt.Errorf("%w: step through a gate: %w", ErrBrowser, err)
		}
		if gateState(next) == state && next.Status < 400 {
			continue
		}
		if next.Status < 400 && !visited(next, page, tried) {
			return next, true, nil
		}
		if next.Status < 400 && known == nil {
			known = &next
		}
		// The page may be another after a failure or a way back: the next way starts from it again.
		if _, err := r.open(ctx, tab, page.URL); err != nil {
			return page, false, fmt.Errorf("%w: back to a gate: %w", ErrBrowser, err)
		}
	}
	return r.deadEnd(ctx, tab, page, known, tried)
}

// deadEnd returns the page that follows when nothing in page leads to a new one: the one that it shows by itself after
// a while or, else, one that is known.
func (r *run) deadEnd(ctx context.Context, tab Tab, page Page, known *Page, tried map[string]bool) (Page, bool,
	error) {
	if later, ok, err := r.byItself(ctx, tab, page, tried); err != nil || ok {
		return later, ok, err
	}
	if known == nil {
		return page, false, nil
	}
	again, err := r.open(ctx, tab, known.URL)
	if err != nil {
		return page, false, fmt.Errorf("%w: back to a gate: %w", ErrBrowser, err)
	}
	return again, true, nil
}

// byItself waits for a page that goes on alone, as the one that installs, and returns the new one, if any.
func (r *run) byItself(ctx context.Context, tab Tab, page Page, tried map[string]bool) (Page, bool, error) {
	for range maxLooks {
		later, ok, err := r.lookAgain(ctx, tab)
		if err != nil || !ok {
			return Page{}, false, err
		}
		if later.Status < 400 && !visited(later, page, tried) {
			return later, true, nil
		}
	}
	return Page{}, false, nil
}

// visited reports whether a step from page led to a page that was seen: the same one, or another address where the
// search was already, which shows now what was written in it.
func visited(next, page Page, tried map[string]bool) bool {
	return tried[gateState(next)] || pathOf(next.URL) != pathOf(page.URL) && tried[pathOf(next.URL)]
}

// gateState tells apart the pages of a gate.
func gateState(p Page) string { return pathOf(p.URL) + "\x00" + p.Fingerprint }

// gateWay is one way to go on from a page of a gate.
type gateWay struct {
	name string
	take func(ctx context.Context, tab Tab) (Page, error)
}

// gateWays returns the ways to go on, the ones that send something first: each form, only with what must be written
// and then with all its fields, and each button beside fields that must be written; the links that stay in the gate;
// the other buttons; and the links that leave it.
func (r *run) gateWays(page Page, admin Role, part string) []gateWay {
	var forms, inside, buttons, outside []gateWay
	for _, e := range page.Elements {
		if e.Selector == "" || leavesSession.MatchString(e.Name+" "+e.Href) {
			continue
		}
		switch {
		case e.isSubmit():
			for _, all := range []bool{false, true} {
				forms = append(forms, gateWay{fmt.Sprintf("send %s %v", e.Selector, all),
					r.sendGate(page, e, e.Form, admin, all)})
			}
		case e.isLink() && r.sameHost(e.Href):
			way := gateWay{"open " + e.Href, func(ctx context.Context, tab Tab) (Page, error) {
				return r.open(ctx, tab, e.Href)
			}}
			if family(pathOf(e.Href)) == part {
				inside = append(inside, way)
			} else {
				outside = append(outside, way)
			}
		case e.isClickable():
			// A button of a script may send the fields around it, as the ones of Livewire: they are filled before.
			forms = append(forms, r.sendBeside(page, e, admin)...)
			buttons = append(buttons, gateWay{"click " + e.Selector, func(ctx context.Context, tab Tab) (Page, error) {
				return tab.Click(ctx, e.Selector)
			}})
		}
	}
	return slices.Concat(forms, inside, buttons, outside)
}

// sendBeside returns the ways to send with the button of a script the fields that it goes with.
func (r *run) sendBeside(page Page, button Element, admin Role) []gateWay {
	form, ok := formBeside(page.Elements, button)
	if !ok {
		return nil
	}
	var out []gateWay
	for _, all := range []bool{false, true} {
		out = append(out, gateWay{fmt.Sprintf("fill and click %s %v", button.Selector, all),
			r.sendGate(page, button, form, admin, all)})
	}
	return out
}

// formBeside returns the form whose fields the button of a script sends: its own one or, for a button outside any, the
// first with fields that must be written and no button of its own. It reports false when there is none.
func formBeside(elements []Element, button Element) (string, bool) {
	for _, f := range elements {
		if !f.Required || f.Hidden || !f.isControl() || button.Form != "" && f.Form != button.Form {
			continue
		}
		sends := slices.ContainsFunc(elements, func(e Element) bool { return e.Form == f.Form && e.isSubmit() })
		if f.Form == button.Form || !sends {
			return f.Form, true
		}
	}
	return "", false
}

// sendGate returns how a form is sent with submit: with the user of the dev and the database of the sandbox where they
// are asked for, the rest as it is or, with all, with a value of its type.
func (r *run) sendGate(page Page, submit Element, form string, admin Role, all bool) func(context.Context,
	Tab) (Page, error) {
	return func(ctx context.Context, tab Tab) (Page, error) {
		fields := formFields(page.Elements, form)
		connection := slices.ContainsFunc(fields, func(e Element) bool { return connectionPart(e) == "host" })
		var fills []Fill
		for _, e := range fields {
			value := cmp.Or(r.connectionValue(e, connection), credentialOutside(e, admin, connection))
			if value == "" && (all || e.Required) {
				value = defaultValue(e)
			}
			if value != "" {
				fills = append(fills, Fill{Selector: e.Selector, Value: value})
			}
		}
		if err := acceptAll(ctx, tab, page.Elements, form); err != nil {
			return Page{}, err
		}
		return tab.Submit(ctx, fills, submit.Selector)
	}
}

// acceptAll ticks the boxes that a form requires, as the terms of the service.
func acceptAll(ctx context.Context, tab Tab, elements []Element, form string) error {
	for _, e := range elements {
		if e.Form == form && e.Type == "checkbox" && e.Required && !e.Hidden && e.Selector != "" {
			if _, err := tab.Click(ctx, e.Selector); err != nil {
				return err
			}
		}
	}
	return nil
}

// credentialOutside is credential for a form that is not the one of a database.
func credentialOutside(e Element, role Role, connection bool) string {
	if connection {
		return ""
	}
	return credential(e, role)
}

// connectionParts match the fields of a connection to a database.
var connectionParts = []struct {
	part string
	name *regexp.Regexp
}{
	{"host", regexp.MustCompile(`(?i)host|server`)},
	{"port", regexp.MustCompile(`(?i)port`)},
	{"password", regexp.MustCompile(`(?i)pass|pwd`)},
	{"user", regexp.MustCompile(`(?i)user`)},
	{"name", regexp.MustCompile(`(?i)database|db_?name|\bname\b|schema`)},
}

func connectionPart(e Element) string {
	for _, p := range connectionParts {
		if p.name.MatchString(e.Field) {
			return p.part
		}
	}
	return ""
}

// connectionValue returns what a field of the form of a connection takes, or "".
func (r *run) connectionValue(e Element, connection bool) string {
	c := r.in.Database
	if !connection || c == nil {
		return ""
	}
	return map[string]string{"host": c.Host, "port": c.Port, "password": c.Password, "user": c.User,
		"name": c.Name}[connectionPart(e)]
}
