package explore

import (
	"slices"

	"github.com/camtordev/bunji/internal/model"
)

// hidden records the links of the page that are in the document but not rendered, such as the items of a closed
// dropdown whose script comes from a CDN the sandbox cannot reach (bluelog's admin menu): their routes are known
// and visited directly, like the declared ones. A link named or addressed like a deletion is skipped, as a visible one
// is.
func (r *run) hidden(page Page) {
	for _, h := range page.HiddenLinks {
		t, ok := r.hiddenTarget(h)
		if !ok {
			continue
		}
		k, known := r.known[t.pattern]
		if !known {
			k = &knownRoute{sample: t.path}
			r.known[t.pattern] = k
		}
		k.linked = true
	}
}

func (r *run) hiddenTarget(h HiddenLink) (target, bool) {
	if destructiveName.MatchString(h.Text) || destructiveName.MatchString(h.Href) {
		return target{}, false
	}
	t, ok := r.data.linkTarget(r.base, h.Href)
	return t, ok && !excluded(r.in.Exclude, t.path) && !r.skip(t.pattern)
}

// openedElsewhere reports whether a role already opened, on another page, a menu with the same links: the navigation of
// a site is on every page, and opening it on each would spend the limit of states in copies of it.
func (r *run) openedElsewhere(role string, page Page, e Element) bool {
	key := role + "\x1fmenu\x1f" + e.Name
	links := 0
	for _, h := range page.HiddenLinks {
		if h.Opener == e.Selector {
			key += "\x1f" + r.sameEverywhere(page, h.Href)
			links++
		}
	}
	if links == 0 {
		return false
	}
	seen := r.expanded[key]
	r.expanded[key] = true
	return seen
}

// sameEverywhere returns the address of a link of a menu as it is on every page: the one that leads to the page itself,
// as the languages of fredbet (/matches?lang=de), counts only for what it adds to it. Behind a proxy the application
// may write its own address without the port.
func (r *run) sameEverywhere(page Page, href string) string {
	u, err := r.base.Parse(href)
	at, atErr := r.base.Parse(page.URL)
	if err != nil || atErr != nil || page.URL == "" || u.Hostname() != at.Hostname() || u.Path != at.Path {
		return href
	}
	return "?" + u.RawQuery
}

// closedMenus records the menus of the page that its own click could not open, because their script comes from the
// Internet: the page declares which element opens each list and where its links lead, and that is how a person gets
// there. Without it the guide knew no way to any page of a menu. What a click did show is not repeated.
func (r *run) closedMenus(role, route, state string, page Page, clicks []clickAction) []item {
	scr := r.rec.screen(route)
	if r.menusOf[role] == nil {
		r.menusOf[role] = map[string]bool{}
	}
	leads := r.leadsTo(role, scr)
	menus := map[string][]Element{}
	for _, h := range page.HiddenLinks {
		t, ok := r.hiddenTarget(h)
		key := h.Text + "\x1f" + h.Href
		if !ok || h.Opener == "" || h.Text == "" || r.menusOf[role][key] {
			continue
		}
		r.menusOf[role][key] = true // the navigation of a site is on every page
		if leads[t.pattern] {
			continue
		}
		menus[h.Opener] = append(menus[h.Opener], Element{Role: "link", Name: h.Text, Tag: "a", Href: h.Href,
			Selector: h.Selector})
	}
	var out []item
	for _, c := range clicks {
		items := menus[c.element.Selector]
		if len(items) == 0 {
			continue
		}
		menu := page
		menu.Elements = items
		id, _ := r.rec.addState(scr, model.StateMenu, sha256Hex([]byte(page.Fingerprint+"\x1fmenu\x1f"+
			c.element.Selector)), menu)
		t := model.Transition{From: state, Action: c.action, To: id, Role: r.rec.roles[role],
			Result: model.ResultSuccess}
		t.ID = model.TransitionID(t.From, t.Action, t.To, t.Role)
		r.rec.transitions[t.ID] = t
		r.rec.claim(id, "observed_by:"+role, "true", screenshotEvidence(id))
		links, _ := r.rec.elementsOf(id, scr, items)
		out = append(out, r.follow(role, id, links)...)
	}
	return out
}

// leadsTo returns the routes that the role already reaches from the states of a screen.
func (r *run) leadsTo(role string, scr *screenAcc) map[string]bool {
	out := map[string]bool{}
	for _, e := range r.rec.edges {
		if e.role == role && slices.Contains(scr.states, e.from) {
			out[e.route] = true
		}
	}
	return out
}
