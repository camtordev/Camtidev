package explore

import (
	"context"
	"fmt"

	"github.com/camtordev/bunji/internal/model"
)

// Frontier is a click left undone when a limit cut the run: the next run, or a run with higher
// limits, starts from it (HU-EXP-02).
type Frontier struct {
	Role     string `json:"role"`
	Route    string `json:"route"`
	State    string `json:"state"`
	Action   string `json:"action"`
	Selector string `json:"selector"`
}

// expand clicks, one at a time, the elements of a page state that may open another state of the
// same page: a dialog, a menu, a dropdown or a tab (HU-EXP-02). Each click starts from the page as
// loaded; a click that changes the structure is a new state with a transition from the page state,
// and a click that leads to another route is followed like a link. States opened by a click are not
// expanded again, which bounds the depth to one click. fresh says that the tab has the page. It returns the routes to
// follow.
func (r *run) expand(ctx context.Context, tab Tab, role string, it item, state string, page Page,
	clicks []clickAction, fresh bool) ([]item, error) {
	if r.expanded[role+"\x1f"+state] {
		return nil, nil
	}
	r.expanded[role+"\x1f"+state] = true
	var out []item
	var repeated []clickAction
	for i, c := range clicks {
		if !r.repeating && r.waits(role) && r.clicks.repeats(role, it.route, c.element) {
			repeated = append(repeated, c)
			continue
		}
		if r.changesSession(c.element) || r.openedElsewhere(role, page, c.element) {
			continue
		}
		if reason := r.limit(); reason != "" {
			r.report.Stopped = reason
			r.addFrontier(role, it.route, state, clicks[i:])
			break
		}
		if !fresh && r.makesRoom(clicksLeft{role: role, state: state, it: it, page: page, clicks: clicks[i:]}) {
			r.leaveRepeated(clicksLeft{role: role, state: state, it: it, page: page}, repeated)
			return out, nil
		}
		if !fresh {
			if _, err := r.open(ctx, tab, r.base.String()+it.path); err != nil {
				return out, fmt.Errorf("%w: reload %s: %w", ErrBrowser, it.path, err)
			}
			r.report.Visits++
		}
		next, same, err := r.click(ctx, tab, role, it, state, page, c)
		if out = append(out, next...); err != nil {
			return out, err
		}
		fresh = same
	}
	r.leaveRepeated(clicksLeft{role: role, state: state, it: it, page: page}, repeated)
	return append(out, r.closedMenus(role, it.route, state, page, clicks)...), nil
}

// click clicks an element of a page and records what it did. It returns the routes to follow and whether the tab still
// shows the page as loaded.
func (r *run) click(ctx context.Context, tab Tab, role string, it item, state string, page Page,
	c clickAction) ([]item, bool, error) {
	after, err := tab.Click(ctx, c.element.Selector)
	if err != nil {
		r.c.deps.Logger.DebugContext(ctx, "click failed", "role", role, "route", it.route,
			"selector", c.element.Selector, "error", err)
		return nil, false, nil
	}
	r.clicks.note(role, it.route, c.element, page, after)
	out, changed := r.clicked(role, it.route, state, page, c, after)
	if err := r.detected(ctx, role, it, state, c, after); err != nil {
		return out, false, err
	}
	closed, err := r.reopen(ctx, tab, role, c.element, after)
	if err != nil {
		return out, false, err
	}
	return out, !changed && !after.Confirmed && !closed, nil
}

// clicked records what a click did and reports whether the page changed. A click that ends on
// another route is followed like a link; one that changes the structure is a new state.
func (r *run) clicked(role, route, state string, page Page, c clickAction, after Page) ([]item, bool) {
	at := r.data.pattern(pathOf(after.URL))
	if after.URL != "" && at != route && at != r.data.pattern(pathOf(page.URL)) {
		reqs := r.rec.requests(role, c.action, after.Requests)
		r.actionRequests(role, c.action, after, reqs)
		t, ok := r.data.linkTarget(r.base, after.URL)
		if !ok {
			return nil, true
		}
		return r.follow(role, state, []linkAction{{action: c.action, target: t}}), true
	}
	fp, base := r.fingerprints(after, page, c.element)
	if fp == base {
		return nil, false
	}
	scr := r.rec.screen(route)
	id, isNew := r.rec.addState(scr, stateKind(c.element, after), fp, after)
	r.rec.claim(id, "observed_by:"+role, "true", screenshotEvidence(id))
	reqs := r.rec.requests(role, c.action, after.Requests)
	r.actionRequests(role, c.action, after, reqs)
	if probs := after.problems(); len(probs) > 0 {
		r.problems(role, route, id, after, reqs, r.mainEvidence(role, c.action, after, reqs))
	}
	t := model.Transition{From: state, Action: c.action, To: id, Role: r.rec.roles[role],
		Result: model.ResultSuccess}
	t.ID = model.TransitionID(t.From, t.Action, t.To, t.Role)
	r.rec.transitions[t.ID] = t
	if !isNew {
		return nil, true
	}
	links, _ := r.rec.elementsOf(id, scr, after.Elements)
	if !r.destroying {
		r.collectWindowForms(form{role: role, route: route, path: pathOf(after.URL), state: id,
			opener: c.element.Selector}, page, after)
		r.collectDestructive(role, route, pathOf(after.URL), id, c.element.Selector, after)
	}
	return r.follow(role, id, links), true
}

// fingerprints returns the fingerprints of the page after a click on e and of the page before it,
// at the granularity of the run. A tab is a state of its own even when its panel has the same
// structure as the page, the tab shown first included: the fine fingerprint adds the name of the
// tab, the coarse one only the fact that a tab is shown, so with it all the tabs of a page are one
// state.
func (r *run) fingerprints(after, before Page, e Element) (string, string) {
	fp, base := after.Fingerprint, before.Fingerprint
	if r.in.Granularity == GranularityCoarse {
		fp, base = coarse(after), coarse(before)
	}
	if e.Role != "tab" {
		return fp, base
	}
	name := e.Name
	if r.in.Granularity == GranularityCoarse {
		name = ""
	}
	return sha256Hex([]byte(fp + "\x1ftab\x1f" + name)), base
}

func coarse(p Page) string {
	if p.Coarse != "" {
		return p.Coarse
	}
	return p.Fingerprint
}

// addFrontier records the clicks left undone.
func (r *run) addFrontier(role, route, state string, clicks []clickAction) {
	for _, c := range clicks {
		r.report.Frontier = append(r.report.Frontier, Frontier{Role: role, Route: route, State: state,
			Action: c.action, Selector: c.element.Selector})
	}
}
