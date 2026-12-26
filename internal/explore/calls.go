package explore

import (
	"net/http"
	"slices"
	"strings"

	"github.com/camtordev/bunji/internal/model"
)

// A route of the API of a single-page application is not a page: opened by address it goes without the token that the
// scripts of the application send in a header, and the server answers 401 to every role. What a role can read there is
// what its own pages got when they called the route (CA-EXP-01.2).

// calls is what the pages of one role got from one route: the evidence of the first answer of each kind, nil without
// one.
type calls struct {
	allowed *model.Evidence
	// denied is a refusal of a request with the session in a header; bare, one of a request without it.
	denied, bare *model.Evidence
}

// noteCall keeps the answer of the system to a GET request that a script of a page of role made. A refusal before the
// login says nothing about the role.
func (r *recorder) noteCall(role string, q Request, ev model.Evidence) {
	if q.SendsSession && !isExternal(q.URL) {
		r.headerSession[role] = true
	}
	path := r.relative(q.URL)
	if q.Method != http.MethodGet || (q.Type != "XHR" && q.Type != "Fetch") || !strings.HasPrefix(path, "/") {
		return
	}
	key := [2]string{role, r.data.pattern(pathOf(path))}
	c := r.calls[key]
	switch {
	case q.Status >= 200 && q.Status < 300 || q.Status == http.StatusNotModified:
		c.allowed = first(c.allowed, ev)
	case q.Status != http.StatusUnauthorized && q.Status != http.StatusForbidden || !r.signedIn(role):
		return
	case q.SendsSession:
		c.denied = first(c.denied, ev)
	default:
		c.bare = first(c.bare, ev)
	}
	r.calls[key] = c
}

// usedSession reports whether a script of the page asked something of the system with a session in a header, and got
// it.
func (p Page) usedSession() bool {
	return slices.ContainsFunc(p.Requests, func(q Request) bool {
		return q.SendsSession && !isExternal(q.URL) && q.Status >= 200 && q.Status < 300
	})
}

func first(old *model.Evidence, ev model.Evidence) *model.Evidence {
	if old != nil {
		return old
	}
	return &ev
}

// useCalls completes the access of role to route with the calls of its pages. The page opened at the address decides
// when it answered; a refusal of the server gives way to what the calls got. A route that answered once is allowed,
// since a record or a filter can be refused on its own.
func (r *recorder) useCalls(role, route string) {
	if scr, ok := r.screens[route]; ok && scr.access[role] != "" && !scr.refused(role) {
		return
	}
	c := r.calls[[2]string{role, route}]
	if c.denied == nil && !r.headerSession[role] {
		c.denied = c.bare // the browser sends the session by itself
	}
	access, ev := AccessAllowed, c.allowed
	if ev == nil {
		access, ev = AccessDenied, c.denied
	}
	if ev == nil {
		return
	}
	scr := r.screen(route)
	scr.access[role], scr.accessEvidence[role] = access, *ev
	scr.called[role] = true
}

// dropUnproven forgets the refusals of the server that prove nothing about a role with its session in a header: the
// server never knew who opened the address. When the browser carries a session too, as in an application of pages with
// an API that asks for a token, only a 401 is forgotten: it is the one that says that nobody was recognized.
func (r *recorder) dropUnproven() {
	for _, scr := range r.screens {
		for role := range scr.access {
			if role == AnonymousRole || !r.headerSession[role] || scr.called[role] || !scr.refused(role) ||
				r.browserSession && scr.refusal[role] != http.StatusUnauthorized {
				continue
			}
			delete(scr.access, role)
			scr.unsettled = true
		}
	}
}

// refused reports whether the server refused role at the address of the screen.
func (s *screenAcc) refused(role string) bool {
	return s.access[role] == AccessDenied && s.refusal[role] != 0
}

// visitor records whether what a visitor without a session got at the address of scr, a screen that some role reached,
// shows that it asks for a login. A route known from the calls of a script may need more than a session to answer at
// its address, so only a 401 proves it. A page of the server that a role opened and a visitor cannot also shows that
// the browser carries the session of the role.
func (r *recorder) visitor(scr *screenAcc, p Page) {
	if p.TimedOut || accessOf(r.data, scr.route, p) != AccessDenied {
		return
	}
	if len(scr.called) > 0 {
		scr.asksLogin = p.Status == http.StatusUnauthorized
		return
	}
	scr.asksLogin = true
	r.browserSession = r.browserSession || serverRefusal(p) != 0
}

// serverRefusal returns the status with which the server itself refused the address: 401, 403, 404 or a redirect. It is
// 0 for a page that loads and then leaves by a script, which does know the session of the role.
func serverRefusal(p Page) int {
	switch p.Status {
	case http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound:
		return p.Status
	}
	for _, q := range p.Requests {
		if q.Type != "Document" {
			continue
		}
		if q.Status >= 300 && q.Status < 400 {
			return q.Status
		}
		break
	}
	return 0
}

// useCalls completes the access of every role to the known routes once the roles have seen the system.
func (r *run) useCalls() {
	for _, role := range r.roles {
		for route := range r.known {
			r.rec.useCalls(role.Name, route)
		}
	}
}
