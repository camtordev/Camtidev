package brain

import (
	"sort"

	"github.com/camtordev/bunji/internal/model"
)

// maxLabels bounds the labels kept on one navigation edge: a list of fifty customers is one way to the
// customer screen, not fifty.
const maxLabels = 6

// navGroup is every transition between two screens by the same kind of action with the same result.
type navGroup struct {
	from, to, via, result string
	destructive           bool
	labels                []string
	locators              map[string][]map[string]any
	roles                 []string
}

// navigation turns the transitions of the model into navigates_to edges between screens, and records which
// role reached which screen.
func (b *builder) navigation() {
	stateScreen := map[string]string{}
	for _, s := range b.m.States {
		stateScreen[s.ID] = b.screenOf[s.Screen]
	}
	actions := map[string]model.Action{}
	for _, a := range b.m.Actions {
		actions[a.ID] = a
	}
	elements := map[string]model.Element{}
	for _, e := range b.m.Elements {
		elements[e.ID] = e
	}
	groups := map[string]*navGroup{}
	var order []string
	for _, t := range b.m.Transitions {
		from, to := stateScreen[t.From], stateScreen[t.To]
		if from == "" || to == "" {
			continue
		}
		a := actions[t.Action]
		key := from + "\x00" + to + "\x00" + string(a.Kind) + "\x00" + string(t.Result)
		g, ok := groups[key]
		if !ok {
			g = &navGroup{from: from, to: to, via: string(a.Kind), result: string(t.Result),
				locators: map[string][]map[string]any{}}
			groups[key] = g
			order = append(order, key)
		}
		g.add(a, elements[a.Element], b.roleName[t.Role])
	}
	for _, key := range order {
		b.navEdge(groups[key])
	}
}

func (g *navGroup) add(a model.Action, el model.Element, role string) {
	g.destructive = g.destructive || a.Destructive
	g.roles = addUnique(g.roles, role)
	label := el.AccessibleName
	if label == "" || len(g.labels) >= maxLabels {
		return
	}
	if _, seen := g.locators[label]; !seen {
		g.labels = append(g.labels, label)
		g.locators[label] = locatorsOf(el.Locators)
	}
}

// locatorsOf keeps the two best locators of an element, best first.
func locatorsOf(locs []model.Locator) []map[string]any {
	sortedLocs := append([]model.Locator(nil), locs...)
	sort.SliceStable(sortedLocs, func(i, j int) bool { return sortedLocs[i].Priority < sortedLocs[j].Priority })
	out := []map[string]any{}
	for i, l := range sortedLocs {
		if i == 2 {
			break
		}
		out = append(out, map[string]any{"strategy": l.Strategy, "value": l.Value, "priority": l.Priority})
	}
	return out
}

func (b *builder) navEdge(g *navGroup) {
	roles := sorted(nonEmpty(g.roles))
	b.edge(g.from, RelNavigatesTo, g.to, map[string]any{"via": g.via, "result": g.result,
		"destructive": g.destructive, "labels": g.labels, "locators": g.locators, "roles": roles})
	for _, r := range roles {
		b.edge(b.role(r), RelCanReach, g.to, nil)
	}
}

// access records, for each route of the exploration, whether each role could open it, and the status of the
// route: a route no link reaches is still in the brain, marked, so a guide never sends anyone there.
func (b *builder) access(routes []RouteAccess) {
	for _, r := range routes {
		id := ScreenID(r.Route)
		acc := b.acc(id)
		acc.routes = addUnique(acc.routes, r.Route)
		for _, h := range r.External {
			acc.external = addUnique(acc.external, h)
		}
		if acc.status == "" || r.Status != "unreachable" {
			acc.status, acc.linked = r.Status, acc.linked || r.Linked
		}
		roles := make([]string, 0, len(r.Access))
		for role := range r.Access {
			roles = append(roles, role)
		}
		sort.Strings(roles)
		for _, role := range roles {
			b.edge(b.role(role), RelAccess, id, map[string]any{"result": r.Access[role]})
		}
		if r.LoginRequired && len(b.guards[id]) == 0 {
			b.guard(id, observedGuard)
		}
	}
}

// observedGuard names the guard of a page that no code explains: the exploration saw it.
const observedGuard = "login (observed)"

// flagUntrusted attaches to each screen the text that tried to instruct an AI, so a chatbot treats it as data.
func (b *builder) flagUntrusted(list []Untrusted) {
	for _, u := range list {
		acc := b.acc(ScreenID(u.Route))
		acc.untrusted = addUnique(acc.untrusted, u.Text)
	}
}
