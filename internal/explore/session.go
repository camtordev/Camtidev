package explore

import (
	"context"
	"fmt"
	"slices"
	"time"
)

// idleTime is how long the session of a role may go without use before it is checked. The roles take turns, and some
// applications close a session after a few minutes without use.
const idleTime = time.Minute

// maxUseless is how many logins in a row that changed nothing are made for a role: some applications send who may not
// see a page to the login, with the session still open.
const maxUseless = 3

// sessions is what a run knows of the sessions that end in the middle of it.
type sessions struct {
	// closers are the selectors of the controls that ended a session.
	closers map[string]bool
	// useless counts, by role, the logins in a row after which the page was still not shown.
	useless map[string]int
	// used is, by role, when its session was last used, and checked when it was last known to be open.
	used, checked map[string]time.Time
}

func newSessions() sessions {
	return sessions{closers: map[string]bool{}, useless: map[string]int{},
		used: map[string]time.Time{}, checked: map[string]time.Time{}}
}

// changesSession reports whether a click on e would open a session with a provider, or end the one there is, whatever
// its name says.
func (r *run) changesSession(e Element) bool {
	return r.session.closers[e.Selector] || r.in.ProviderLogin && r.providerControl([]Element{e}) >= 0
}

// awake makes sure that the session of a role is open before it is used again after a while. Without this, the pages
// that the role asks for next would look like ones that it may not see (Unify Store, that ends it in five minutes).
func (r *run) awake(ctx context.Context, tab Tab, role string) error {
	now := r.c.deps.Clock.Now()
	last, before := r.session.used[role]
	r.session.used[role] = now
	if !before {
		r.session.checked[role] = now // the login was just made
		return nil
	}
	if now.Sub(last) < idleTime {
		return nil
	}
	_, err := r.checkSession(ctx, tab, role)
	return err
}

// checkSession opens again the session of a role when it is closed, at most once in each idleTime, and reports whether
// it looked.
func (r *run) checkSession(ctx context.Context, tab Tab, role string) (bool, error) {
	now := r.c.deps.Clock.Now()
	last, ok := r.session.checked[role]
	if !ok || now.Sub(last) < idleTime || role == AnonymousRole || !r.loggedIn(role) {
		return false, nil
	}
	r.session.checked[role] = now
	in, err := r.relogin(ctx, tab, role)
	if err == nil && !in {
		r.c.deps.Logger.WarnContext(ctx, "the session ended and could not be opened again", "role", role)
	}
	return true, err
}

// recheck opens a page once more when it was refused to a role whose session has not been checked for a while.
func (r *run) recheck(ctx context.Context, tab Tab, role string, it item, page Page) (Page, error) {
	if accessOf(r.data, it.route, page) != AccessDenied {
		return page, nil
	}
	looked, err := r.checkSession(ctx, tab, role)
	if err != nil || !looked {
		return page, err
	}
	again, err := r.open(ctx, tab, r.base.String()+it.path)
	if err != nil {
		return page, fmt.Errorf("%w: visit %s: %w", ErrBrowser, it.path, err)
	}
	return again, nil
}

// asksToEnter reports whether a visit to route ended in a page that asks for a password: the login that is known, or
// another one of the application, as the one of the panel of Django, whose own pages do not go to the login of the
// shop.
func (r *run) asksToEnter(route string, page Page) bool {
	at := r.data.pattern(pathOf(page.URL))
	return page.hasPassword() && (r.isLogin(at) || at != route && loginRoute.MatchString(pathOf(page.URL)))
}

// revive returns the page of it as role sees it with its session: when the visit ends in the login, the session may
// have ended, and then the role logs in again and the page is opened once more. Without this every page after that
// would be one that the role may not see (ordering, whose button to leave has no name).
func (r *run) revive(ctx context.Context, tab Tab, role string, it item, page Page) (Page, error) {
	if role == AnonymousRole || !r.loggedIn(role) || r.isLogin(it.route) || !r.asksToEnter(it.route, page) {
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
