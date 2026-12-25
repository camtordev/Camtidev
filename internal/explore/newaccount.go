package explore

import (
	"context"
	"fmt"
	"net/http"

	"github.com/camtordev/bunji/internal/model"
)

// newAccountTab is the tab with the session that the sign-up of the visitor opened. It is not the name of a role.
const newAccountTab = "\x00new account"

// noteSignUp keeps that the sign-up of the visitor opened a session. The account is new, unlike the ones of the roles,
// which are confirmed and complete so that they can sign in.
func (r *run) noteSignUp(f form, after Page) {
	if f.role == AnonymousRole && !r.public && after.URL != "" && !after.hasPassword() &&
		(Page{Elements: f.fields}).hasPassword() && r.data.pattern(pathOf(after.URL)) != f.route {
		r.signedUp = true
	}
}

// keepNewAccount sets apart the tab where the visitor signed up; its next page gets another one.
func (r *run) keepNewAccount() {
	if tab, ok := r.tabs[AnonymousRole]; ok && r.signedUp && r.tabs[newAccountTab] == nil {
		r.tabs[newAccountTab] = tab
		delete(r.tabs, AnonymousRole)
	}
}

// visitNewAccount opens with the new account the pages that sent everybody else to another one, such as the notice to
// confirm the address or the first steps: only an account in that situation sees them (SafeZone and ordering). They are
// recorded without a role, since none of the system reaches them.
func (r *run) visitNewAccount(ctx context.Context) error {
	tab := r.tabs[newAccountTab]
	if tab == nil {
		return nil
	}
	for _, route := range sortedKeys(r.known) {
		scr := r.rec.screens[route]
		if scr == nil || !scr.sentAllAway() || len(scr.states) > 0 || r.skip(route) || r.limit() != "" {
			continue
		}
		page, err := r.open(ctx, tab, r.base.String()+r.known[route].sample)
		if err != nil {
			return fmt.Errorf("%w: visit %s: %w", ErrBrowser, route, err)
		}
		r.report.Visits++
		r.c.deps.Logger.InfoContext(ctx, "page tried with a new account", "route", route, "status", page.Status,
			"url", r.rec.relative(page.URL))
		if page.TimedOut || page.Status >= http.StatusBadRequest || accessOf(r.data, route, page) == AccessDenied {
			continue
		}
		id, _ := r.rec.addState(scr, model.StatePage, page.Fingerprint, page)
		r.rec.elementsOf(id, scr, page.Elements)
		scr.asksLogin = true
	}
	return nil
}

// sentAllAway reports whether every role that opened the screen was sent to another page, without an error.
func (s *screenAcc) sentAllAway() bool {
	for role, a := range s.access {
		if a == AccessAllowed || s.refusal[role] >= http.StatusBadRequest {
			return false
		}
	}
	return len(s.access) > 0
}
