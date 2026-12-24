package explore

import (
	"context"
	"fmt"
	"slices"
)

// maxUseless is how many logins in a row that changed nothing are made for a role: some applications send who may not
// see a page to the login, with the session still open.
const maxUseless = 3

// sessions is what a run knows of the sessions that end in the middle of it.
type sessions struct {
	// closers are the selectors of the controls that ended a session.
	closers map[string]bool
	// useless counts, by role, the logins in a row after which the page was still not shown.
	useless map[string]int
}

func newSessions() sessions {
	return sessions{closers: map[string]bool{}, useless: map[string]int{}}
}

// changesSession reports whether a click on e would open a session with a provider, or end the one there is, whatever
// its name says.
func (r *run) changesSession(e Element) bool {
	return r.session.closers[e.Selector] || r.in.ProviderLogin && r.providerControl([]Element{e}) >= 0
}

// revive returns the page of it as role sees it with its session: when the visit ends in the login, the session may
// have ended, and then the role logs in again and the page is opened once more. Without this every page after that
// would be one that the role may not see (ordering, whose button to leave has no name).
func (r *run) revive(ctx context.Context, tab Tab, role string, it item, page Page) (Page, error) {
	if role == AnonymousRole || !r.loggedIn(role) || r.isLogin(it.route) || !page.hasPassword() ||
		!r.isLogin(r.data.pattern(pathOf(page.URL))) {
		r.session.useless[role] = 0
		return page, nil
	}
	if r.session.useless[role] >= maxUseless {
		return page, nil
	}
	r.session.useless[role]++
	if in, err := r.relogin(ctx, tab, role); err != nil || !in {
		return page, err
	}
	again, err := r.open(ctx, tab, r.base.String()+it.path)
	if err != nil {
		return page, fmt.Errorf("%w: visit %s: %w", ErrBrowser, it.path, err)
	}
	if !again.hasPassword() {
		r.session.useless[role] = 0
		r.c.deps.Logger.InfoContext(ctx, "the session had ended, logged in again", "role", role, "route", it.route)
	}
	return again, nil
}

// reopen logs role in again when the click on e ended its session, which its requests say, and reports whether it did.
// That control is not used again.
func (r *run) reopen(ctx context.Context, tab Tab, role string, e Element, after Page) (bool, error) {
	if role == AnonymousRole || !slices.ContainsFunc(after.Requests, func(q Request) bool {
		return !isExternal(q.URL) && endsSession.MatchString(pathOf(q.URL))
	}) {
		return false, nil
	}
	r.session.closers[e.Selector] = true
	r.c.deps.Logger.InfoContext(ctx, "a control ended the session, logging in again", "role", role,
		"selector", e.Selector)
	_, err := r.relogin(ctx, tab, role)
	return true, err
}
