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

// visitGuests visits without a session the pages that every role was sent away from. No role shows them, so their
// fields and messages were missing from the model (the sign-up and the password reset of simple-django and albumy).
// Each page gets its own tab, since a sign-up can open a session. A page that sends the visitor away too, such as to
// the login, is only recorded as denied.
func (r *run) visitGuests(ctx context.Context) error {
	for _, route := range sortedKeys(r.guests) {
		k := r.known[route]
		if k == nil || r.visited[AnonymousRole][route] || r.rec.allowed(route) || r.skip(route) {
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

// allowed reports whether some role saw route.
func (r *recorder) allowed(route string) bool {
	for _, a := range r.screen(route).access {
		if a == AccessAllowed {
			return true
		}
	}
	return false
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
