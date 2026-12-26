package explore

import (
	"context"
	"slices"
	"strings"
)

// The controls of the frame of a system, as the one that changes its theme, are on every page and do the same on all of
// them, and so do the buttons of each row of a list. Health-Care has one that was clicked 94 times with the same
// result, and internara spent its twenty minutes on them before the first form. They are clicked too, after the rest.

// clickedSoFar is what the clicks of a run have shown.
type clickedSoFar struct {
	// by has the controls that each role clicked, and at the ones clicked on each route by some role.
	by, at map[[2]string]bool
	// results has what each control did, and on which routes.
	results map[string]map[string]map[string]bool
}

func newClickedSoFar() clickedSoFar {
	return clickedSoFar{by: map[[2]string]bool{}, at: map[[2]string]bool{},
		results: map[string]map[string]map[string]bool{}}
}

// sameAsBefore is on how many routes a control must have done the same for the next ones not to be expected to differ.
const sameAsBefore = 2

// repeats reports whether a click is not expected to show anything new: the role already used the control, which was
// used on this same route or did the same on every route where it was.
func (c clickedSoFar) repeats(role, route string, e Element) bool {
	control := controlOf(e)
	if !c.by[[2]string{role, control}] {
		return false // it may be the way of this role to a page
	}
	if c.at[[2]string{route, control}] {
		return true
	}
	results := c.results[control]
	if len(results) != 1 {
		return false
	}
	for _, routes := range results {
		return len(routes) >= sameAsBefore
	}
	return false
}

// note keeps what a click did.
func (c clickedSoFar) note(role, route string, e Element, before, after Page) {
	control := controlOf(e)
	c.by[[2]string{role, control}], c.at[[2]string{route, control}] = true, true
	if c.results[control] == nil {
		c.results[control] = map[string]map[string]bool{}
	}
	result := resultOf(before, after)
	if c.results[control][result] == nil {
		c.results[control][result] = map[string]bool{}
	}
	c.results[control][result][route] = true
}

// controlOf is the same for a control on every page, and for the ones of each row of a list. One without a name is told
// by its place.
func controlOf(e Element) string {
	place := ""
	if strings.TrimSpace(e.Name) == "" {
		place = digits.ReplaceAllString(e.Selector, "")
	}
	return strings.Join([]string{e.Role, digits.ReplaceAllString(e.Name, ""), place}, "\x1f")
}

// resultOf tells what a click added to the page, or the page that it led to.
func resultOf(before, after Page) string {
	if pathOf(after.URL) != pathOf(before.URL) {
		return pathOf(after.URL)
	}
	had := map[string]bool{}
	for _, e := range before.Elements {
		had[e.Role+"\x1f"+e.Name] = true
	}
	var added []string
	for _, e := range after.Elements {
		if name := e.Role + "\x1f" + e.Name; !had[name] {
			added = append(added, name)
		}
	}
	slices.Sort(added)
	return strings.Join(slices.Compact(added), "\x1e")
}

// leaveRepeated keeps for the end the clicks of a page that are not expected to show anything new.
func (r *run) leaveRepeated(l clicksLeft, repeated []clickAction) {
	if len(repeated) == 0 {
		return
	}
	l.clicks = repeated
	l.page.Screenshot, l.page.Capture, l.it.page = nil, nil, nil
	r.repeated = append(r.repeated, l)
}

// expandRepeated makes the clicks of the next page that were left for the end.
func (r *run) expandRepeated(ctx context.Context) error {
	l := r.repeated[0]
	r.repeated = r.repeated[1:]
	delete(r.expanded, l.role+"\x1f"+l.state)
	r.repeating = true
	_, err := r.expand(ctx, r.tabs[l.role], l.role, l.it, l.state, l.page, l.clicks, false)
	r.repeating = false
	return err
}
