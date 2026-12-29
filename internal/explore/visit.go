package explore

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/camtordev/bunji/internal/model"
)

// pageOf returns the page of it: the one that a click or a login opened, or the one of its address, which is opened
// again when the session of the role had ended. An address may have been opened already by itself (bare.go), and that
// page says as much about the session as any other: the panel of Unify_Store was refused after the data was put back.
func (r *run) pageOf(ctx context.Context, tab Tab, role string, it item) (Page, error) {
	if it.page != nil && !it.direct {
		return *it.page, nil
	}
	var page Page
	if it.page != nil {
		page = *it.page
	} else {
		if err := r.awake(ctx, tab, role); err != nil {
			return Page{}, err
		}
		var err error
		if page, err = r.open(ctx, tab, r.base.String()+it.path); err != nil {
			return page, fmt.Errorf("%w: visit %s: %w", ErrBrowser, it.path, err)
		}
	}
	page, err := r.revive(ctx, tab, role, it, page)
	if err != nil {
		return page, err
	}
	return r.recheck(ctx, tab, role, it, page)
}

// visit loads the route of it, unless its page is already loaded, records what the role saw and
// returns the links to follow. Only link elements of the page lead anywhere: its text never does
// (CA-EXP-09.1).
func (r *run) visit(ctx context.Context, tab Tab, role string, it item) ([]item, error) {
	page, err := r.pageOf(ctx, tab, role, it)
	if err != nil {
		return nil, err
	}
	r.report.Visits++
	r.visited[role][it.route] = true
	if page.limited() {
		r.unseen(role, it.route)
		return nil, nil
	}
	k, ok := r.known[it.route]
	if !ok {
		k = &knownRoute{sample: it.path}
		r.known[it.route] = k
	}
	if it.via != "" || it.page != nil && !it.direct {
		k.linked = true // reached by the login or from the start page
	}
	actionKey := it.key()
	reqs := r.rec.requests(role, actionKey, page.Requests)
	main := r.mainEvidence(role, actionKey, page, reqs)
	access := accessOf(r.data, it.route, page)
	r.rec.access(role, it.route, access, main)
	if access == AccessDenied {
		r.refused(role, it, page)
		return nil, nil
	}
	if r.signUp(role, it.route, page) {
		r.guests[it.route] = true
	}
	state, links, clicks := r.rec.state(role, it.route, page)
	r.problems(role, it.route, state, page, reqs, main)
	r.content(it.route, page)
	r.noteEmails(it.route, page)
	r.noteProvider(role, it, page)
	r.collectForms(role, it, state, page)
	r.collectDestructive(role, it.route, it.path, state, "", page)
	if it.via != "" {
		r.actionRequests(role, it.via, page, reqs)
	}
	out := r.follow(role, state, links)
	r.hidden(page)
	if page.hasPassword() {
		return out, nil // a login form is not expanded: a click could end or change the session
	}
	more, err := r.buttons(ctx, tab, role, it, state, page, clicks)
	return append(out, more...), err
}

// key names what opened the page in the evidence: the action that led to it, or the visit to its address.
func (it item) key() string {
	if it.via != "" {
		return it.via
	}
	return "visit " + it.route
}

// refused keeps what the refusal of a page tells of it.
func (r *run) refused(role string, it item, page Page) {
	scr := r.rec.screen(it.route)
	scr.refusal[role] = serverRefusal(page)
	if page.URL != "" && r.data.pattern(pathOf(page.URL)) != it.route {
		scr.sentAway[role] = true // whatever the other page answered
	}
	r.noteTurnedAway(role, it, page)
	if r.guestOnly(role, it.route, page) {
		r.guests[it.route] = true
	}
}

// follow records the links of a state and returns the routes they lead to.
func (r *run) follow(role, state string, links []linkAction) []item {
	var out []item
	for _, l := range links {
		if excluded(r.in.Exclude, l.target.path) {
			r.addExcluded(l.target.path)
			continue
		}
		if r.skip(l.target.pattern) {
			continue // a partial run keeps this link from the previous model
		}
		k, ok := r.known[l.target.pattern]
		if !ok {
			k = &knownRoute{sample: l.target.sample()}
			r.known[l.target.pattern] = k
		} else if l.target.query != "" && !strings.Contains(k.sample, "?") {
			k.sample = l.target.sample() // the page of a record shows nothing without it
		}
		k.linked = true
		r.rec.edges = append(r.rec.edges, edge{role: role, from: state, action: l.action, route: l.target.pattern})
		out = append(out, item{path: k.sample, route: l.target.pattern, via: l.action})
	}
	return out
}

// mainEvidence returns the evidence of the main document request; a visit without one, such as a
// timeout, gets a record of its own.
func (r *run) mainEvidence(role, actionKey string, page Page, reqs []model.Evidence) model.Evidence {
	for i, q := range page.Requests {
		if q.Type == "Document" {
			return reqs[i]
		}
	}
	main := Request{Method: "GET", URL: page.URL, Type: "Document", Status: page.Status, Failed: page.TimedOut}
	if page.TimedOut {
		main.Error = string(ProblemTimeout)
	}
	return r.rec.requests(role, actionKey+" (main)", []Request{main})[0]
}

// accessOf decides whether the role reached route: 401, 403 and 404 deny it, as does a redirect to
// another route, such as the login form.
func accessOf(data dataValues, route string, p Page) Access {
	switch p.Status {
	case 401, 403, 404:
		return AccessDenied
	}
	// An application that adds its first route to the address, as "/" to "/#/home", showed the page that was asked.
	if at := data.pattern(pathOf(p.URL)); p.URL != "" && at != route && data.pattern(withoutHash(at)) != route {
		return AccessDenied
	}
	return AccessAllowed
}

// problems records the technical failures of a visit with their evidence: the screenshot of the
// state and the request involved.
func (r *run) problems(role, route, state string, page Page, reqs []model.Evidence, main model.Evidence) {
	scr := r.rec.screen(route)
	for _, p := range page.problems() {
		p.Role = role
		p.Evidence = []string{state}
		switch p.Kind {
		case ProblemServerError, ProblemTimeout:
			p.Evidence = append(p.Evidence, main.Ref)
		case ProblemFailedRequest:
			p.Evidence = append(p.Evidence, failedRequests(page, reqs)...)
		}
		scr.problems = append(scr.problems, p)
	}
	for _, h := range page.externalHosts() {
		if !slices.Contains(scr.external, h) {
			scr.external = append(scr.external, h)
		}
	}
}

func failedRequests(page Page, reqs []model.Evidence) []string {
	var out []string
	for i, q := range page.Requests {
		if failedRequest(q) && !isExternal(q.URL) {
			out = append(out, reqs[i].Ref)
		}
	}
	return out
}

// actionRequests records the requests an action produced as facts of the action (CA-EXP-06.3):
// documents, XHR and fetch calls, and any failed request. A failure marks the action with errors.
func (r *run) actionRequests(role, action string, page Page, reqs []model.Evidence) {
	for i, q := range page.Requests {
		keep := q.Type == "Document" || q.Type == "XHR" || q.Type == "Fetch" || q.Failed || q.Status >= 500
		if !keep {
			continue
		}
		rel := r.rec.relative(q.URL)
		value := statusText(q.Status)
		if q.Failed {
			value = "failed: " + q.Error
		}
		r.rec.claim(action, "request:"+role+":"+q.Method+" "+rel, value, reqs[i])
	}
	r.actionFailed(action, page, reqs...)
	r.worked[action] = r.worked[action] || len(page.problems()) == 0
}

// content records the text blocks addressed to an AI as content of the route (CA-EXP-09.1).
func (r *run) content(route string, page Page) {
	scr := r.rec.screen(route)
	for _, text := range instructions(page.Text) {
		if slices.Contains(scr.content, text) {
			continue
		}
		scr.content = append(scr.content, text)
		r.report.Content = append(r.report.Content, Content{Route: route, Text: text})
	}
}
