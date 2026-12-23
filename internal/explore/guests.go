package explore

import (
	"context"
	"fmt"

	"github.com/camtordev/bunji/internal/model"
)

// guestOnly reports whether the application sent role away from a page without an error: the pages for who has not
// logged in, such as the sign-up or the password reset, do that with every user of the system.
func (r *run) guestOnly(role string, page Page) bool {
	return role != AnonymousRole && page.Status < 400 && !page.TimedOut && r.loggedIn(role)
}

// signUp reports whether a page a role saw asks for a password and is not the login: a sign-up open to everybody or a
// change of password. The role does not send it, since it could lose its session or its password; a visitor can.
func (r *run) signUp(role, route string, page Page) bool {
	return role != AnonymousRole && page.hasPassword() && !r.isLogin(route) && r.loggedIn(role)
}

func (r *run) isLogin(route string) bool {
	return r.loginPath != "" && route == r.data.pattern(r.loginPath)
}

// guestForm reports whether the forms of a page with a password can be probed: the ones a visitor without a session
// sees, other than the login.
func (r *run) guestForm(role, route string) bool {
	return role == AnonymousRole && r.guests[route] && !r.isLogin(route)
}

// visitGuests visits without a session the pages that every role was sent away from. No role shows them, so their
// fields and messages were missing from the model (the sign-up and the password reset of simple-django and albumy).
// The pages with a password that a role did see are visited too, to probe the sign-up without risking its session.
// Each page gets its own tab, since a sign-up can open a session. A page that sends the visitor away too, such as to
// the login, is only recorded as denied.
func (r *run) visitGuests(ctx context.Context) error {
	for _, route := range sortedKeys(r.guests) {
		k := r.known[route]
		if k == nil || r.visited[AnonymousRole][route] || r.isLogin(route) || r.skip(route) {
			continue
		}
		if reason := r.limit(); reason != "" {
			r.stop(reason, AnonymousRole, route)
			continue
		}
		if err := r.visitGuest(ctx, item{path: k.sample, route: route}); err != nil {
			return err
		}
	}
	return nil
}

func (r *run) visitGuest(ctx context.Context, it item) error {
	tab, err := r.c.deps.Browser.Open(ctx)
	if err != nil {
		return fmt.Errorf("%w: open tab: %w", ErrBrowser, err)
	}
	if old, ok := r.tabs[AnonymousRole]; ok {
		if err := old.Close(ctx); err != nil {
			r.c.deps.Logger.WarnContext(ctx, "close tab", "role", AnonymousRole, "error", err)
		}
	}
	r.tabs[AnonymousRole] = tab
	if r.visited[AnonymousRole] == nil {
		r.visited[AnonymousRole] = map[string]bool{}
		r.rec.roles[AnonymousRole] = model.RoleID(AnonymousRole)
	}
	if _, err := r.visit(ctx, tab, AnonymousRole, it); err != nil {
		return err
	}
	return r.probeForms(ctx)
}

// sawGuestPage reports whether a page showed itself to the visitor without a session.
func (r *recorder) sawGuestPage() bool {
	for _, scr := range r.screens {
		if scr.access[AnonymousRole] == AccessAllowed {
			return true
		}
	}
	return false
}
