package model

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
)

// Feature is a screen or flow found by SearchFeatures.
type Feature struct {
	// Kind is "screen" or "flow".
	Kind string
	ID   string
	// Text is the title of the screen or the goal of the flow in the requested language.
	Text string
	// Score is how many words of the query matched.
	Score int
}

// Feature kinds.
const (
	FeatureScreen = "screen" // FeatureScreen is a screen.
	FeatureFlow   = "flow"   // FeatureFlow is a flow.
)

// Path is the shortest sequence of actions between two states; no steps means same state.
type Path struct {
	Steps []Step
}

// Step is one transition of a path with what the user acts on.
type Step struct {
	Transition  string
	From        string
	To          string
	Action      string
	ActionKind  ActionKind
	Element     string
	ElementName string
}

// ScreenStatus is the status and visibility of a screen. For a hidden screen only ID and
// Visibility are set: the agent says it is not available without describing it.
type ScreenStatus struct {
	ID           string
	Route        string
	Title        string
	Visibility   Visibility
	TechStatus   TechStatus
	Roles        []string
	Descriptions map[string]string
	DevMessage   map[string]string
}

// index is the default Query: an in-memory graph of a model.
type index struct {
	m        *Model
	roles    map[string]Role
	screens  map[string]Screen
	states   map[string]State
	elements map[string]Element
	actions  map[string]Action
	fields   map[string]Field
	rules    map[string]Rule
	facts    map[string]Fact
	evidence map[string]Evidence
	trans    map[string]Transition
	out      map[string][]Transition // transitions by origin state, sorted by ID
}

// NewQuery returns the Query over m. m must not change while the Query is in use.
func NewQuery(m *Model) Query {
	x := &index{
		m:        m,
		roles:    byID(m.Roles, func(e Role) string { return e.ID }),
		screens:  byID(m.Screens, func(e Screen) string { return e.ID }),
		states:   byID(m.States, func(e State) string { return e.ID }),
		elements: byID(m.Elements, func(e Element) string { return e.ID }),
		actions:  byID(m.Actions, func(e Action) string { return e.ID }),
		fields:   byID(m.Fields, func(e Field) string { return e.ID }),
		rules:    byID(m.Rules, func(e Rule) string { return e.ID }),
		facts:    byID(m.Facts, func(e Fact) string { return e.ID }),
		evidence: byID(m.Evidence, func(e Evidence) string { return e.ID }),
		trans:    byID(m.Transitions, func(e Transition) string { return e.ID }),
		out:      map[string][]Transition{},
	}
	for _, t := range m.Transitions {
		x.out[t.From] = append(x.out[t.From], t)
	}
	for k := range x.out {
		slices.SortFunc(x.out[k], func(a, b Transition) int { return cmp.Compare(a.ID, b.ID) })
	}
	return x
}

func byID[T any](items []T, id func(T) string) map[string]T {
	out := make(map[string]T, len(items))
	for _, it := range items {
		out[id(it)] = it
	}
	return out
}

// visibleScreen returns a screen that exists and is not hidden (CA-MOD-04.3).
func (x *index) visibleScreen(id string) (Screen, bool) {
	s, ok := x.screens[id]
	return s, ok && s.Visibility != VisibilityHidden
}

// visibleState returns a state whose screen is visible.
func (x *index) visibleState(id string) (State, bool) {
	st, ok := x.states[id]
	if !ok {
		return State{}, false
	}
	_, ok = x.visibleScreen(st.Screen)
	return st, ok
}

// allows reports whether role may open the screen; a screen without roles is public.
func allows(s Screen, role string) bool {
	return len(s.Roles) == 0 || slices.Contains(s.Roles, role)
}

// ScreenStatus implements Query.
func (x *index) ScreenStatus(screen string) (ScreenStatus, error) {
	s, ok := x.screens[screen]
	if !ok {
		return ScreenStatus{}, fmt.Errorf("%w: screen %s", ErrNotFound, screen)
	}
	if s.Visibility == VisibilityHidden {
		return ScreenStatus{ID: s.ID, Visibility: VisibilityHidden}, nil
	}
	return ScreenStatus{
		ID: s.ID, Route: s.Route, Title: s.Title, Visibility: s.Visibility, TechStatus: s.TechStatus,
		Roles: slices.Clone(s.Roles), Descriptions: maps.Clone(s.Descriptions), DevMessage: maps.Clone(s.DevMessage),
	}, nil
}

// ElementLocators implements Query.
func (x *index) ElementLocators(element string) ([]Locator, error) {
	e, ok := x.elements[element]
	if !ok {
		return nil, fmt.Errorf("%w: element %s", ErrNotFound, element)
	}
	if _, ok := x.visibleState(e.State); !ok {
		return nil, fmt.Errorf("%w: element %s", ErrNotFound, element)
	}
	out := slices.Clone(e.Locators)
	slices.SortStableFunc(out, func(a, b Locator) int { return cmp.Compare(a.Priority, b.Priority) })
	return out, nil
}
