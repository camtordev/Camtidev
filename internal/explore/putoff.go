package explore

import (
	"context"
	"slices"
)

// The time goes from what says most to what says least: first every page is seen, then their buttons are clicked, and
// then the forms are sent. Clicking each button of a page as soon as it was seen left half of a panel of forty pages
// without a single visit (invento).

// clicksLeft are the buttons of a page state that wait until the known pages have been seen.
type clicksLeft struct {
	role, state string
	it          item
	page        Page
	clicks      []clickAction
}

// buttons clicks the buttons of a page that was just visited, or leaves them for later when they can wait.
func (r *run) buttons(ctx context.Context, tab Tab, role string, it item, state string, page Page,
	clicks []clickAction) ([]item, error) {
	if r.waits(role) {
		r.putOff(role, it, state, page, clicks)
		return nil, nil
	}
	return r.expand(ctx, tab, role, it, state, page, clicks, true)
}

// waits reports whether the clicks of a role can wait. The pages of a visitor cannot when it explores beside the roles:
// each one has a tab of its own, that the next one takes.
func (r *run) waits(role string) bool {
	return r.tabs[role] != nil && slices.ContainsFunc(r.roles, func(x Role) bool { return x.Name == role })
}

// putOff keeps the clicks of a state for later, once for each role.
func (r *run) putOff(role string, it item, state string, page Page, clicks []clickAction) {
	again := slices.ContainsFunc(r.left, func(l clicksLeft) bool { return l.role == role && l.state == state })
	if again || r.expanded[role+"\x1f"+state] {
		return
	}
	page.Screenshot, page.Capture, it.page = nil, nil, nil
	r.left = append(r.left, clicksLeft{role: role, state: state, it: it, page: page, clicks: clicks})
}

// expandNext clicks the buttons of the next state that waits. What they lead to is known from then on, and visited
// before the next one.
func (r *run) expandNext(ctx context.Context) error {
	l := r.left[0]
	r.left = r.left[1:]
	_, err := r.expand(ctx, r.tabs[l.role], l.role, l.it, l.state, l.page, l.clicks, false)
	return err
}
