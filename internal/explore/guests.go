package explore

import (
	"context"
	"fmt"
	"maps"
	"net/http"
	"slices"

	"github.com/camtordev/bunji/internal/model"
)

// guestOnly reports whether the application sent role away from a page without an error: the pages for who has not
// logged in, such as the sign-up or the password reset, do that with every user of the system. Some send to a home that
// the author took out, so the answer of another address does not count (crud_application).
func (r *run) guestOnly(role, route string, page Page) bool {
	sentAway := page.Status == http.StatusNotFound && page.URL != "" && r.data.pattern(pathOf(page.URL)) != route
	return role != AnonymousRole && (page.Status < 400 || sentAway) && !page.TimedOut && r.loggedIn(role)
}

// signUp reports whether a page a role saw asks for a password and is not the login: a sign-up open to everybody or a
// change of password. The role does not send it, since it could lose its session or its password; a visitor can.
func (r *run) signUp(role, route string, page Page) bool {
	return role != AnonymousRole && page.hasPassword() && !r.isLogin(route) && r.loggedIn(role)
}

// explorePublic explores as a visitor when no role could sign in: a captcha or a wrong password must not cost the pages
// that anybody sees (My-Blog-layui). The failed logins stay in the report.
func (r *run) explorePublic(ctx context.Context) error {
	if !r.in.CheckGuests || r.only != nil ||
		slices.ContainsFunc(r.report.Logins, func(l Login) bool { return l.OK }) ||
		slices.ContainsFunc(r.roles, func(role Role) bool { return role.Name == AnonymousRole }) {
		return nil
	}
	visitor := Role{Name: AnonymousRole}
	r.roles = append(r.roles, visitor)
	r.rec.roles[AnonymousRole] = model.RoleID(AnonymousRole)
	r.visited[AnonymousRole] = map[string]bool{}
	err := r.exploreRole(ctx, visitor)
	r.public = true
	// The logins are the ones of the dev: a visitor has none to report.
	r.report.Logins = slices.DeleteFunc(r.report.Logins, func(l Login) bool { return l.Role == AnonymousRole })
	return err
}

func (r *run) isLogin(route string) bool {
	return r.loginPath != "" && route == r.data.pattern(r.loginPath)
}

// guestForm reports whether the forms of a page with a password can be probed: the ones a visitor without a session
// sees, other than the login.
func (r *run) guestForm(role, route string) bool {
	return role == AnonymousRole && r.guests[route] && !r.isLogin(route)
}

// glanceGuests opens every known route, and then the ones for a visitor, before any form is sent. The forms of a large
// application can use all the time, and then the sign-up and the recovery of the password, the easiest pages, were
// never seen (ordering). visitGuests comes back to them for their forms while there is time.
func (r *run) glanceGuests(ctx context.Context) error {
	if err := r.visitKnown(ctx); err != nil {
		return err
	}
	for _, route := range sortedKeys(r.guests) {
		k := r.known[route]
		if k == nil || r.isLogin(route) || r.skip(route) || r.limit() != "" {
			continue
		}
		tab, err := r.visitorTab(ctx)
		if err != nil {
			return err
		}
		forms, seen := len(r.forms), maps.Clone(r.formSeen)
		if _, err := r.visit(ctx, tab, AnonymousRole, item{path: k.sample, route: route}); err != nil {
			return err
		}
		r.forms, r.formSeen = r.forms[:forms], seen
		delete(r.visited[AnonymousRole], route)
	}
	return nil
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
	tab, err := r.visitorTab(ctx)
	if err != nil {
		return err
	}
	if _, err := r.visit(ctx, tab, AnonymousRole, it); err != nil {
		return err
	}
	return r.probeForms(ctx)
}

// visitorTab opens a tab without a session, in the place of the last one of the visitor.
func (r *run) visitorTab(ctx context.Context) (Tab, error) {
	tab, err := r.c.deps.Browser.Open(ctx)
	if err != nil {
		return nil, fmt.Errorf("%w: open tab: %w", ErrBrowser, err)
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
	return tab, nil
}

// checkGuests opens without a session the pages that some role saw and marks the ones that send the visitor away: they
// ask for a login, which the code may say nowhere near the page, as when a middleware of the whole application decides
// it, or the language is one whose checks are not read. It records no state: nothing new is explored.
func (r *run) checkGuests(ctx context.Context) error {
	if !r.in.CheckGuests || r.only != nil || !slices.ContainsFunc(r.report.Logins, func(l Login) bool {
		return l.OK && l.Role != AnonymousRole
	}) {
		return nil
	}
	tab, err := r.c.deps.Browser.Open(ctx)
	if err != nil {
		return fmt.Errorf("%w: open tab: %w", ErrBrowser, err)
	}
	defer func() { _ = tab.Close(context.WithoutCancel(ctx)) }()
	for _, route := range sortedKeys(r.known) {
		scr := r.rec.screens[route]
		if scr == nil || scr.public || !scr.seen() || r.skip(route) || !r.c.deps.Clock.Now().Before(r.deadline) {
			continue
		}
		page, err := r.open(ctx, tab, r.base.String()+r.known[route].sample)
		if err != nil {
			return fmt.Errorf("%w: visit %s: %w", ErrBrowser, route, err)
		}
		r.rec.visitor(scr, page)
	}
	return nil
}

// seen reports whether some role with a session saw the screen and nobody tried it without one.
func (s *screenAcc) seen() bool {
	if _, tried := s.access[AnonymousRole]; tried {
		return false
	}
	return s.allowed()
}

// allowed reports whether some role reached the screen.
func (s *screenAcc) allowed() bool {
	for _, a := range s.access {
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
