package model

import (
	"fmt"
	"slices"
)

// ShortestPath implements Query with a breadth-first search over the successful transitions of
// the role whose destination screen is visible and open to the role (CA-MOD-04.1, CA-MOD-04.3).
// Neighbours are visited by transition ID, so ties always resolve the same way (CA-MOD-04.4).
func (x *index) ShortestPath(from, to, role string) (Path, error) {
	if _, ok := x.roles[role]; !ok {
		return Path{}, fmt.Errorf("%w: role %s", ErrNotFound, role)
	}
	for _, id := range []string{from, to} {
		if _, ok := x.visibleState(id); !ok {
			return Path{}, fmt.Errorf("%w: state %s", ErrNotFound, id)
		}
	}
	prev := map[string]Transition{}
	seen := map[string]bool{from: true}
	queue := []string{from}
	for len(queue) > 0 && !seen[to] {
		cur := queue[0]
		queue = queue[1:]
		for _, t := range x.out[cur] {
			if seen[t.To] || !x.usable(t, role) {
				continue
			}
			seen[t.To] = true
			prev[t.To] = t
			queue = append(queue, t.To)
		}
	}
	if !seen[to] {
		return Path{}, fmt.Errorf("%w: from %s to %s for role %s", ErrNoPath, from, to, role)
	}
	var steps []Step
	for cur := to; cur != from; {
		t := prev[cur]
		steps = append(steps, x.step(t))
		cur = t.From
	}
	slices.Reverse(steps)
	return Path{Steps: steps}, nil
}

// usable reports whether a transition is a valid action of the role: its own transition, with
// success, towards a visible screen the role may open.
func (x *index) usable(t Transition, role string) bool {
	if t.Role != role || t.Result != ResultSuccess {
		return false
	}
	st, ok := x.visibleState(t.To)
	if !ok {
		return false
	}
	return allows(x.screens[st.Screen], role)
}

func (x *index) step(t Transition) Step {
	a := x.actions[t.Action]
	e := x.elements[a.Element]
	return Step{
		Transition: t.ID, From: t.From, To: t.To, Action: a.ID, ActionKind: a.Kind,
		Element: e.ID, ElementName: e.AccessibleName,
	}
}
