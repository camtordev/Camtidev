package regen

import (
	"slices"

	"github.com/camtordev/bunji/internal/model"
)

// Reused is what Merge copied from the previous model.
type Reused struct {
	// Screens are the IDs of the screens copied.
	Screens []string
	// States are the IDs of the states copied; their screenshots come from the previous evidence.
	States []string
	// Evidence are the IDs of the evidence copied.
	Evidence []string
}

// Merge adds to next the entities of the screens of prev that the plan did not explore again, with their
// IDs (CA-REG-02.2). An entity already in next stays as next has it. Transitions and flows are kept only
// when every state and transition they name is in the result.
func Merge(prev, next *model.Model, affected []string) (*model.Model, Reused) {
	out := *next
	m := merger{prev: prev, out: &out, owner: newOwners(prev), affected: affected, keep: map[string]bool{}}
	var r Reused
	r.Screens = m.screens()
	r.States = m.states()
	m.elements()
	m.fields()
	m.rules()
	m.actions()
	m.transitions()
	m.flows()
	r.Evidence = m.facts()
	m.discrepancies()
	return &out, r
}

// merger copies the kept entities of prev into out; keep holds the IDs copied or already in out.
type merger struct {
	prev, out *model.Model
	owner     owners
	affected  []string
	keep      map[string]bool
}

// kept reports whether an entity of prev belongs to a screen that was not explored again. Such a screen can
// still be in next, when a form led to it: its other states come from prev.
func (m *merger) kept(id string) bool {
	scr := m.owner.screen(id)
	return scr != "" && !slices.Contains(m.affected, scr) && m.keep[scr]
}

func copyKept[T any](m *merger, from []T, into *[]T, id func(T) string, keep func(T) bool) []string {
	have := map[string]bool{}
	for _, x := range *into {
		have[id(x)] = true
		m.keep[id(x)] = true
	}
	var added []string
	for _, x := range from {
		if have[id(x)] || !keep(x) {
			continue
		}
		*into = append(*into, x)
		m.keep[id(x)] = true
		added = append(added, id(x))
	}
	return added
}

func (m *merger) screens() []string {
	return copyKept(m, m.prev.Screens, &m.out.Screens, func(s model.Screen) string { return s.ID },
		func(s model.Screen) bool { return !slices.Contains(m.affected, s.ID) })
}

func (m *merger) states() []string {
	return copyKept(m, m.prev.States, &m.out.States, func(s model.State) string { return s.ID },
		func(s model.State) bool { return m.kept(s.ID) })
}

func (m *merger) elements() {
	copyKept(m, m.prev.Elements, &m.out.Elements, func(e model.Element) string { return e.ID },
		func(e model.Element) bool { return m.kept(e.ID) })
}

func (m *merger) fields() {
	copyKept(m, m.prev.Fields, &m.out.Fields, func(f model.Field) string { return f.ID },
		func(f model.Field) bool { return m.kept(f.ID) })
}

func (m *merger) rules() {
	copyKept(m, m.prev.Rules, &m.out.Rules, func(r model.Rule) string { return r.ID },
		func(r model.Rule) bool { return m.kept(r.ID) })
}

func (m *merger) actions() {
	copyKept(m, m.prev.Actions, &m.out.Actions, func(a model.Action) string { return a.ID },
		func(a model.Action) bool { return m.kept(a.ID) })
}

func (m *merger) transitions() {
	copyKept(m, m.prev.Transitions, &m.out.Transitions, func(t model.Transition) string { return t.ID },
		func(t model.Transition) bool {
			// A link from a screen explored again to a reused one is not followed in a partial run; it
			// comes from prev when its states and action are still there.
			into := m.kept(t.To)
			return (m.kept(t.ID) || into) && m.keep[t.From] && m.keep[t.To] && m.keep[t.Action] &&
				m.has(m.out.Roles, t.Role)
		})
}

func (m *merger) has(roles []model.Role, id string) bool {
	return slices.ContainsFunc(roles, func(r model.Role) bool { return r.ID == id })
}

func (m *merger) flows() {
	copyKept(m, m.prev.Flows, &m.out.Flows, func(f model.Flow) string { return f.ID },
		func(f model.Flow) bool {
			if !m.has(m.out.Roles, f.Role) {
				return false
			}
			for _, t := range f.Transitions {
				if !m.keep[t] {
					return false
				}
			}
			return true
		})
}

// facts copies the facts about kept entities and the evidence they cite, and returns the evidence copied.
func (m *merger) facts() []string {
	var evidence []string
	byID := map[string]model.Evidence{}
	for _, ev := range m.prev.Evidence {
		byID[ev.ID] = ev
	}
	added := copyKept(m, m.prev.Facts, &m.out.Facts, func(f model.Fact) string { return f.ID },
		func(f model.Fact) bool { return m.kept(f.Subject) })
	for _, id := range added {
		i := slices.IndexFunc(m.prev.Facts, func(f model.Fact) bool { return f.ID == id })
		evidence = append(evidence, m.prev.Facts[i].Evidence...)
	}
	for _, s := range m.prev.States {
		if m.keep[s.ID] && s.Screenshot != "" {
			evidence = append(evidence, s.Screenshot)
		}
	}
	slices.Sort(evidence)
	evidence = slices.Compact(evidence)
	var copied []model.Evidence
	for _, id := range evidence {
		if ev, ok := byID[id]; ok {
			copied = append(copied, ev)
		}
	}
	return copyKept(m, copied, &m.out.Evidence, func(e model.Evidence) string { return e.ID },
		func(model.Evidence) bool { return true })
}

func (m *merger) discrepancies() {
	copyKept(m, m.prev.Discrepancies, &m.out.Discrepancies, func(d model.Discrepancy) string { return d.ID },
		func(d model.Discrepancy) bool {
			for _, f := range d.Facts {
				if !m.keep[f] {
					return false
				}
			}
			return len(d.Facts) > 0
		})
}
