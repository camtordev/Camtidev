package review

import (
	"slices"

	"github.com/camtordev/bunji/internal/model"
)

// removed holds the IDs taken out of the published model.
type removed map[string]bool

func (r removed) has(id string) bool { return r[id] }

// prune removes the hidden screens and what hangs from them: their states, elements, fields, rules
// and actions, the transitions that enter or leave them, the flows that use those transitions, and
// the facts about all of them. It drops the source excerpts and the evidence no fact or state uses
// any more (G.2 of the plan).
func prune(m *model.Model, hidden []string) {
	gone := removed{}
	for _, id := range hidden {
		gone[id] = true
	}
	m.Screens = slices.DeleteFunc(m.Screens, func(s model.Screen) bool { return gone.has(s.ID) })
	m.States = drop(m.States, gone, func(s model.State) (string, bool) { return s.ID, gone.has(s.Screen) })
	m.Elements = drop(m.Elements, gone, func(e model.Element) (string, bool) { return e.ID, gone.has(e.State) })
	m.Fields = drop(m.Fields, gone, func(f model.Field) (string, bool) { return f.ID, gone.has(f.Screen) })
	m.Rules = drop(m.Rules, gone, func(r model.Rule) (string, bool) { return r.ID, gone.has(r.Field) })
	m.Actions = drop(m.Actions, gone, func(a model.Action) (string, bool) { return a.ID, gone.has(a.Element) })
	m.Transitions = drop(m.Transitions, gone, func(t model.Transition) (string, bool) {
		return t.ID, gone.has(t.From) || gone.has(t.To) || gone.has(t.Action)
	})
	m.Flows = drop(m.Flows, gone, func(f model.Flow) (string, bool) {
		return f.ID, slices.ContainsFunc(f.Transitions, gone.has)
	})
	m.Facts = drop(m.Facts, gone, func(f model.Fact) (string, bool) { return f.ID, gone.has(f.Subject) })
	m.Discrepancies = slices.DeleteFunc(m.Discrepancies, func(d model.Discrepancy) bool {
		return slices.ContainsFunc(d.Facts, gone.has)
	})
	used := map[string]bool{}
	for _, f := range m.Facts {
		for _, e := range f.Evidence {
			used[e] = true
		}
	}
	for _, s := range m.States {
		used[s.Screenshot] = true
	}
	m.Evidence = slices.DeleteFunc(m.Evidence, func(e model.Evidence) bool { return !used[e.ID] })
	for i := range m.Evidence {
		m.Evidence[i].Excerpt = ""
	}
}

// drop removes the items whose test says so and records their IDs in gone, so that what hangs from
// them goes too.
func drop[T any](items []T, gone removed, test func(T) (string, bool)) []T {
	return slices.DeleteFunc(items, func(it T) bool {
		id, out := test(it)
		if out {
			gone[id] = true
		}
		return out
	})
}
