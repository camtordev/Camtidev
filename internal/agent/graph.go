package agent

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/camtordev/bunji/internal/model"
)

// graph indexes the parts of the model the agent reads directly. Entities of hidden screens are
// left out, so the agent never describes them nor accepts them as references.
type graph struct {
	m        *model.Model
	query    model.Query
	ids      map[string]bool
	screens  map[string]model.Screen
	states   map[string]model.State
	elements map[string]model.Element
	actions  map[string]model.Action
	byScreen map[string][]model.State
	byState  map[string][]model.Element
	fields   map[string][]model.Field
	observed map[string]bool // state + "\x1f" + role name
}

func newGraph(m *model.Model) *graph {
	g := &graph{m: m, query: model.NewQuery(m), ids: map[string]bool{}, screens: map[string]model.Screen{},
		states: map[string]model.State{}, elements: map[string]model.Element{}, actions: map[string]model.Action{},
		byScreen: map[string][]model.State{}, byState: map[string][]model.Element{},
		fields: map[string][]model.Field{}, observed: map[string]bool{}}
	for _, s := range m.Screens {
		if s.Visibility != model.VisibilityHidden {
			g.screens[s.ID] = s
			g.ids[s.ID] = true
		}
	}
	g.indexStates()
	for _, r := range m.Roles {
		g.ids[r.ID] = true
	}
	for _, f := range m.Facts {
		if role, ok := strings.CutPrefix(f.Predicate, "observed_by:"); ok && f.Status == model.FactCurrent {
			g.observed[f.Subject+"\x1f"+role] = true
		}
	}
	return g
}

// indexStates indexes the states, elements, actions, fields and rules of the visible screens.
func (g *graph) indexStates() {
	for _, st := range g.m.States {
		if _, ok := g.screens[st.Screen]; ok {
			g.states[st.ID] = st
			g.byScreen[st.Screen] = append(g.byScreen[st.Screen], st)
			g.ids[st.ID] = true
		}
	}
	for _, e := range g.m.Elements {
		if _, ok := g.states[e.State]; ok {
			g.elements[e.ID] = e
			g.byState[e.State] = append(g.byState[e.State], e)
			g.ids[e.ID] = true
		}
	}
	for _, a := range g.m.Actions {
		if _, ok := g.elements[a.Element]; ok {
			g.actions[a.ID] = a
			g.ids[a.ID] = true
		}
	}
	visibleField := map[string]bool{}
	for _, f := range g.m.Fields {
		if _, ok := g.screens[f.Screen]; ok {
			g.fields[f.Screen] = append(g.fields[f.Screen], f)
			g.ids[f.ID] = true
			visibleField[f.ID] = true
		}
	}
	for _, r := range g.m.Rules {
		if visibleField[r.Field] {
			g.ids[r.ID] = true
		}
	}
	for _, t := range g.m.Transitions {
		if g.ids[t.From] && g.ids[t.To] {
			g.ids[t.ID] = true
		}
	}
}

// role returns the role named name, or the first role of the model when name is empty.
func (g *graph) role(name string) (model.Role, error) {
	roles := slices.Clone(g.m.Roles)
	slices.SortFunc(roles, func(a, b model.Role) int { return cmp.Compare(a.Name, b.Name) })
	for _, r := range roles {
		if name == "" || r.Name == name {
			return r, nil
		}
	}
	if name == "" {
		return model.Role{}, nil
	}
	return model.Role{}, fmt.Errorf("%w: role %q is not in the model", ErrInvalidConfig, name)
}

// screenOf returns the visible screen whose route matches path.
func (g *graph) screenOf(path string) (model.Screen, bool) {
	s, ok := MatchScreen(g.m, path)
	if !ok || s.Visibility == model.VisibilityHidden {
		return model.Screen{}, false
	}
	return s, true
}

// currentState picks the state of a screen the client most likely sees: one observed for the role,
// then one with transitions of the role, then the first by ID.
func (g *graph) currentState(screen, roleID, roleName string) (model.State, bool) {
	states := slices.Clone(g.byScreen[screen])
	if len(states) == 0 {
		return model.State{}, false
	}
	rank := func(st model.State) int {
		r := 0
		if g.observed[st.ID+"\x1f"+roleName] {
			r -= 2
		}
		if g.hasTransitions(st.ID, roleID) {
			r--
		}
		return r
	}
	slices.SortFunc(states, func(a, b model.State) int {
		return cmp.Or(cmp.Compare(rank(a), rank(b)), cmp.Compare(a.ID, b.ID))
	})
	return states[0], true
}

func (g *graph) hasTransitions(state, roleID string) bool {
	return slices.ContainsFunc(g.m.Transitions, func(t model.Transition) bool {
		return t.From == state && t.Role == roleID && t.Result == model.ResultSuccess
	})
}

// MatchScreen returns the screen of the model whose GET route pattern matches path. A pattern
// segment in braces matches any segment; among several matches the one with fewer of them wins.
func MatchScreen(m *model.Model, path string) (model.Screen, bool) {
	segs := segments(path)
	var best model.Screen
	bestParams := -1
	for _, s := range m.Screens {
		if s.Method != "" && s.Method != "GET" {
			continue
		}
		params, ok := matchRoute(segments(s.Route), segs)
		if ok && (bestParams < 0 || params < bestParams || (params == bestParams && s.ID < best.ID)) {
			best, bestParams = s, params
		}
	}
	return best, bestParams >= 0
}

func segments(p string) []string {
	p, _, _ = strings.Cut(p, "?")
	return strings.FieldsFunc(p, func(r rune) bool { return r == '/' })
}

func matchRoute(pattern, segs []string) (int, bool) {
	if len(pattern) != len(segs) {
		return 0, false
	}
	params := 0
	for i, p := range pattern {
		switch {
		case strings.HasPrefix(p, "{") && strings.HasSuffix(p, "}"):
			params++
		case p != segs[i]:
			return 0, false
		}
	}
	return params, true
}

// screenOfID returns the screen a visible screen, state, element, action, field or rule belongs to.
func (g *graph) screenOfID(id string) string {
	if _, ok := g.screens[id]; ok {
		return id
	}
	if st, ok := g.states[id]; ok {
		return st.Screen
	}
	if e, ok := g.elements[id]; ok {
		return g.states[e.State].Screen
	}
	if ac, ok := g.actions[id]; ok {
		return g.screenOfID(ac.Element)
	}
	for screen, fields := range g.fields {
		for _, f := range fields {
			if f.ID == id {
				return screen
			}
		}
	}
	for _, r := range g.m.Rules {
		if r.ID == id {
			return g.screenOfID(r.Field)
		}
	}
	return ""
}
