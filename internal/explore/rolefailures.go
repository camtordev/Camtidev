package explore

import (
	"maps"
	"slices"

	"github.com/camtordev/bunji/internal/model"
)

// settleRoleFailures leaves out of the screens the failures that only some roles saw: the screen works, and those roles
// have no access that works. The report keeps them apart, with who saw them (D-21). A screen that fails for every role
// that reaches it stays "with errors".
func (r *run) settleRoleFailures() {
	dropped := map[string]bool{}
	for _, route := range sortedKeys(r.rec.screens) {
		scr := r.rec.screens[route]
		failing := map[string]bool{}
		for _, p := range scr.problems {
			failing[p.Role] = true
		}
		clean := r.cleanStates(scr, failing)
		if len(failing) == 0 || len(clean) == 0 {
			continue
		}
		scr.roleProblems, scr.problems = scr.problems, nil
		for _, p := range scr.roleProblems {
			if !p.breaksPage() {
				continue // that role sees the page, with a part that fails
			}
			scr.access[p.Role] = AccessError
			if state := p.Evidence[0]; !clean[state] {
				dropped[state] = true
			}
		}
		scr.states = slices.DeleteFunc(scr.states, func(id string) bool { return dropped[id] })
		if len(scr.states) > 0 {
			scr.title = r.rec.states[scr.states[0]].Name
		}
	}
	r.settleActions()
	r.rec.forget(dropped)
}

// cleanStates returns the states of the page that a role without failures saw.
func (r *run) cleanStates(scr *screenAcc, failing map[string]bool) map[string]bool {
	out := map[string]bool{}
	for role, access := range scr.access {
		if state, ok := r.rec.firstState[[2]string{role, scr.route}]; ok && access == AccessAllowed && !failing[role] {
			out[state] = true
		}
	}
	return out
}

// breaksPage reports whether the problem leaves the role without the page.
func (p Problem) breaksPage() bool {
	return p.Kind == ProblemServerError || p.Kind == ProblemTimeout || p.Kind == ProblemBlank
}

// settleActions leaves out the failures of the actions that worked for some role.
func (r *run) settleActions() {
	r.rec.claims = slices.DeleteFunc(r.rec.claims, func(c model.Claim) bool {
		return c.Predicate == "tech_status" && r.worked[c.Subject] && len(r.failed[c.Subject]) > 0
	})
}

// forget removes some states with all that was only in them: what the page of an error shows is not of the system.
func (r *recorder) forget(states map[string]bool) {
	if len(states) == 0 {
		return
	}
	gone := maps.Clone(states)
	shots := map[string]bool{}
	for id := range states {
		shots[screenshotEvidence(id).ID] = true
		delete(r.states, id)
	}
	maps.DeleteFunc(r.elements, func(id string, e model.Element) bool {
		gone[id] = gone[id] || states[e.State]
		return states[e.State]
	})
	maps.DeleteFunc(r.actions, func(id string, a model.Action) bool {
		gone[id] = gone[id] || gone[a.Element]
		return gone[a.Element]
	})
	maps.DeleteFunc(r.transitions, func(_ string, t model.Transition) bool {
		return states[t.From] || states[t.To] || gone[t.Action]
	})
	maps.DeleteFunc(r.firstState, func(_ [2]string, id string) bool { return states[id] })
	r.edges = slices.DeleteFunc(r.edges, func(e edge) bool { return states[e.from] || gone[e.action] })
	r.forgetFields(gone, shots)
	r.claims = slices.DeleteFunc(r.claims, func(c model.Claim) bool { return gone[c.Subject] })
	r.forgetEvidence(shots)
}

// forgetEvidence takes the removed screenshots from the claims that also stand on others, and the claims that only
// stood on them.
func (r *recorder) forgetEvidence(shots map[string]bool) {
	left := r.claims[:0]
	for _, c := range r.claims {
		had := len(c.Evidence)
		c.Evidence = slices.DeleteFunc(slices.Clone(c.Evidence), func(e model.Evidence) bool { return shots[e.ID] })
		if had == 0 || len(c.Evidence) > 0 {
			left = append(left, c)
		}
	}
	r.claims = left
}

// forgetFields adds to gone the fields that only the removed states showed, and takes from the others the element that
// went with them.
func (r *recorder) forgetFields(gone, shots map[string]bool) {
	seen := map[string]bool{}
	for _, c := range r.claims {
		if _, ok := r.fields[c.Subject]; ok && slices.ContainsFunc(c.Evidence, func(e model.Evidence) bool {
			return !shots[e.ID]
		}) {
			seen[c.Subject] = true
		}
	}
	for id, f := range r.fields {
		switch {
		case !seen[id]:
			gone[id] = true
			delete(r.fields, id)
		case gone[f.Element]:
			f.Element = ""
			r.fields[id] = f
		}
	}
}
