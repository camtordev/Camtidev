package brain

import (
	"slices"
	"sort"
	"strings"

	"github.com/camtordev/bunji/internal/model"
)

// systemID is the ID of the root node.
const systemID = "system"

// builder accumulates the nodes and edges of one brain.
type builder struct {
	m        *model.Model
	nodes    map[string]Node
	edges    map[string]Edge
	facts    map[string]model.Fact
	evidence map[string]model.Evidence
	roleName map[string]string
	// screenOf maps a model screen ID to the ID of its node.
	screenOf map[string]string
	screens  map[string]*screenAcc
	// guarded are the screens with a guard.
	guarded map[string]bool
}

// screenAcc gathers the screens of the model that share one node.
type screenAcc struct {
	routes, methods, titles, sources, origins, untrusted, external []string
	explored                                                       bool
	status                                                         string
	linked                                                         bool
}

// Build returns the brain of the published model in, with the access of the exploration when present.
func Build(in Input) Graph {
	b := newBuilder(in.Model)
	b.system(in)
	b.roles()
	b.screenNodes()
	b.fields()
	b.navigation()
	b.access(in.Routes)
	b.flagUntrusted(in.Untrusted)
	b.flushScreens()
	return Graph{Project: in.Project, Nodes: sortedNodes(b.nodes), Edges: sortedEdges(b.edges)}
}

func newBuilder(m *model.Model) *builder {
	if m == nil {
		m = &model.Model{}
	}
	b := &builder{m: m, nodes: map[string]Node{}, edges: map[string]Edge{}, facts: map[string]model.Fact{},
		evidence: map[string]model.Evidence{}, roleName: map[string]string{}, screenOf: map[string]string{},
		screens: map[string]*screenAcc{}, guarded: map[string]bool{}}
	for _, f := range m.Facts {
		b.facts[f.ID] = f
	}
	for _, e := range m.Evidence {
		b.evidence[e.ID] = e
	}
	for _, r := range m.Roles {
		b.roleName[r.ID] = r.Name
	}
	return b
}

// node adds a node, or merges attrs into the one with the same ID.
func (b *builder) node(id, kind string, attrs map[string]any) {
	n, ok := b.nodes[id]
	if !ok {
		b.nodes[id] = Node{ID: id, Kind: kind, Attrs: attrs}
		return
	}
	for k, v := range attrs {
		if _, set := n.Attrs[k]; !set {
			n.Attrs[k] = v
		}
	}
}

// edge adds an edge once; edges are equal when they join the same nodes by the same relation with the same
// attributes.
func (b *builder) edge(from, rel, to string, attrs map[string]any) {
	if attrs == nil {
		attrs = map[string]any{}
	}
	key := from + "\x00" + rel + "\x00" + to + "\x00" + canonical(attrs)
	b.edges[key] = Edge{From: from, Rel: rel, To: to, Attrs: attrs}
}

func (b *builder) system(in Input) {
	var comps []map[string]any
	for _, c := range b.m.Components {
		comps = append(comps, map[string]any{"path": c.Path, "language": c.Language, "framework": c.Framework})
	}
	attrs := map[string]any{"name": in.Project.Name, "components": comps}
	if len(in.Coverage) > 0 {
		attrs["coverage"] = in.Coverage
	}
	if len(in.Untrusted) > 0 {
		attrs["untrusted_texts"] = len(in.Untrusted)
	}
	b.node(systemID, KindSystem, attrs)
}

func (b *builder) roles() {
	for _, r := range b.m.Roles {
		b.role(r.Name)
	}
}

func (b *builder) role(name string) string {
	id := "role:" + name
	b.node(id, KindRole, map[string]any{"name": name})
	b.edge(systemID, RelHasRole, id, nil)
	return id
}

// screenNodes merges the screens of the model by normalized route and records their guards and sources.
func (b *builder) screenNodes() {
	states, count := map[string][]string{}, map[string]int{}
	for _, s := range b.m.States {
		count[s.Screen]++
		if s.Name != "" {
			states[s.Screen] = append(states[s.Screen], s.Name)
		}
	}
	for _, s := range b.m.Screens {
		id := ScreenID(s.Route)
		b.screenOf[s.ID] = id
		acc := b.acc(id)
		acc.routes = addUnique(acc.routes, s.Route)
		acc.methods = addUnique(acc.methods, s.Method)
		acc.titles = addUnique(acc.titles, s.Title)
		for _, name := range states[s.ID] {
			acc.titles = addUnique(acc.titles, name)
		}
		acc.explored = acc.explored || count[s.ID] > 0
		b.screenFacts(id, acc, s.Facts)
	}
}

func (b *builder) acc(id string) *screenAcc {
	if a, ok := b.screens[id]; ok {
		return a
	}
	a := &screenAcc{}
	b.screens[id] = a
	return a
}

// screenFacts reads the guards and the code references of the facts of a screen.
func (b *builder) screenFacts(id string, acc *screenAcc, factIDs []string) {
	for _, fid := range factIDs {
		f, ok := b.facts[fid]
		if !ok {
			continue
		}
		acc.origins = addUnique(acc.origins, string(f.Origin))
		var guards []string
		switch f.Predicate {
		case "route.middleware":
			guards = strings.Split(f.Value, ",")
		case "route.middlewares":
			guards = accessGuards(f.Value)
		}
		for _, g := range guards {
			b.guard(id, strings.TrimSpace(g))
		}
		for _, eid := range f.Evidence {
			if ref, ok := b.codeRef(eid); ok {
				acc.sources = addUnique(acc.sources, ref)
			}
		}
	}
}

func (b *builder) guard(screen, name string) {
	if name == "" {
		return
	}
	b.node("guard:"+name, KindGuard, map[string]any{"name": name})
	b.edge(screen, RelProtectedBy, "guard:"+name, nil)
	b.guarded[screen] = true
}

// codeRef returns the "path:line" of an evidence that points to code.
func (b *builder) codeRef(id string) (string, bool) {
	e, ok := b.evidence[id]
	if !ok || e.Kind == model.EvidenceScreenshot || e.Kind == model.EvidenceNetwork || !strings.Contains(e.Ref, ":") {
		return "", false
	}
	return e.Ref, true
}

// flushScreens writes the screen nodes once every source of them was read.
func (b *builder) flushScreens() {
	for id, a := range b.screens {
		attrs := map[string]any{"route": strings.TrimPrefix(id, "screen:"), "explored": a.explored,
			"title": strings.Join(nonEmpty(a.titles), " / "), "method": strings.Join(nonEmpty(a.methods), ",")}
		setList(attrs, "aliases", without(a.routes, attrs["route"].(string)))
		setList(attrs, "source", sorted(a.sources))
		setList(attrs, "origins", sorted(a.origins))
		setList(attrs, "untrusted_text", a.untrusted)
		setList(attrs, "external_unavailable", sorted(a.external))
		if a.status != "" {
			attrs["status"], attrs["linked"] = a.status, a.linked
		}
		b.node(id, KindScreen, attrs)
		b.edge(systemID, RelHasScreen, id, nil)
	}
}

// ScreenID is the node ID of a route: every parameter segment (":x" or "{x}") becomes ":id", so the route
// of the code and the route of the exploration meet in one node.
func ScreenID(route string) string {
	return "screen:" + NormalizeRoute(route)
}

// NormalizeRoute replaces every parameter segment of route with ":id".
func NormalizeRoute(route string) string {
	parts := strings.Split(route, "/")
	for i, p := range parts {
		if strings.HasPrefix(p, ":") || (strings.HasPrefix(p, "{") && strings.HasSuffix(p, "}")) {
			parts[i] = ":id"
		}
	}
	return strings.Join(parts, "/")
}

func addUnique(list []string, v string) []string {
	if slices.Contains(list, v) {
		return list
	}
	return append(list, v)
}

func nonEmpty(list []string) []string {
	var out []string
	for _, v := range list {
		if v != "" {
			out = append(out, v)
		}
	}
	return out
}

func without(list []string, v string) []string {
	var out []string
	for _, x := range list {
		if x != v {
			out = append(out, x)
		}
	}
	return out
}

func sorted(list []string) []string {
	out := slices.Clone(list)
	sort.Strings(out)
	return out
}

func setList(attrs map[string]any, key string, list []string) {
	if len(list) > 0 {
		attrs[key] = list
	}
}
