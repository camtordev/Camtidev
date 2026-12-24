package model

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
)

// Prefixes of the predicates that build rules and their messages.
const (
	predRule    = "rule:"
	predMessage = "message:"
)

// group is every fact about one predicate of one subject.
type group struct {
	subject, predicate string
	facts              []*Fact
}

// candidate is one value of a group with the facts that assert it.
type candidate struct {
	value   string
	facts   []*Fact
	origins []Origin
	rank    int
}

// reconcile resolves every group of facts by source rank (CA-MOD-03.1), records a discrepancy for
// each contradiction (CA-MOD-03.2), sets the confidence of every fact and applies the reconciled
// values to the entities. Messages are applied after the rules they belong to.
func reconcile(m *Model) error {
	resetFactLinks(m)
	groups := groupFacts(m)
	slices.SortStableFunc(groups, func(a, b group) int {
		return cmp.Compare(isMessage(a.predicate), isMessage(b.predicate))
	})
	idx := newEntityIndex(m)
	for _, g := range groups {
		value := resolve(m, g)
		if err := idx.apply(g, value); err != nil {
			return err
		}
	}
	idx.finish()
	return nil
}

func isMessage(predicate string) int {
	if strings.HasPrefix(predicate, predMessage) {
		return 1
	}
	return 0
}

// resetFactLinks clears the fact lists of the entities: Build derives them from the claims.
func resetFactLinks(m *Model) {
	for i := range m.Screens {
		m.Screens[i].Facts = nil
	}
	for i := range m.Fields {
		m.Fields[i].Facts = nil
	}
	for i := range m.Rules {
		m.Rules[i].Facts = nil
	}
	for i := range m.Actions {
		m.Actions[i].Facts = nil
	}
}

// groupFacts groups the facts by subject and predicate, in that order.
func groupFacts(m *Model) []group {
	byKey := map[[3]string]int{}
	var groups []group
	for i := range m.Facts {
		f := &m.Facts[i]
		k := [3]string{f.Subject, f.Predicate}
		if additive(f.Predicate) {
			k[2] = f.Value
		}
		pos, ok := byKey[k]
		if !ok {
			pos = len(groups)
			byKey[k] = pos
			groups = append(groups, group{subject: f.Subject, predicate: f.Predicate})
		}
		groups[pos].facts = append(groups[pos].facts, f)
	}
	slices.SortFunc(groups, func(a, b group) int {
		return cmp.Or(cmp.Compare(a.subject, b.subject), cmp.Compare(a.predicate, b.predicate))
	})
	return groups
}

// additive reports whether several values of a predicate are all true, instead of a contradiction: a field can have
// more than one custom rule, and a route more than one guard.
func additive(predicate string) bool {
	return predicate == predRule+string(RuleCustom) || predicate == "route.middleware"
}

// resolve picks the value of a group: highest source rank, then most distinct sources, then the
// lowest value, so the result never depends on input order. It returns the winning value.
func resolve(m *Model, g group) string {
	cands := candidates(g)
	slices.SortFunc(cands, func(a, b candidate) int {
		return cmp.Or(cmp.Compare(b.rank, a.rank), cmp.Compare(len(b.origins), len(a.origins)),
			cmp.Compare(a.value, b.value))
	})
	for i, c := range cands {
		conf := ConfidenceOf(c.origins)
		for _, f := range c.facts {
			f.Confidence, f.Status = conf, FactCurrent
			if i > 0 {
				f.Status = FactConflict
			}
		}
	}
	if len(cands) > 1 {
		m.Discrepancies = append(m.Discrepancies, discrepancy(g, cands))
	}
	return cands[0].value
}

func candidates(g group) []candidate {
	var out []candidate
	for _, f := range g.facts {
		pos := slices.IndexFunc(out, func(c candidate) bool { return c.value == f.Value })
		if pos < 0 {
			pos = len(out)
			out = append(out, candidate{value: f.Value})
		}
		c := &out[pos]
		c.facts = append(c.facts, f)
		if !slices.Contains(c.origins, f.Origin) {
			c.origins = append(c.origins, f.Origin)
		}
		c.rank = max(c.rank, f.Origin.Rank())
	}
	for i := range out {
		slices.Sort(out[i].origins)
	}
	return out
}

func discrepancy(g group, cands []candidate) Discrepancy {
	var ids, losers []string
	for i, c := range cands {
		for _, f := range c.facts {
			ids = append(ids, f.ID)
		}
		if i > 0 {
			losers = append(losers, fmt.Sprintf("%q from %s", c.value, joinOrigins(c.origins)))
		}
	}
	slices.Sort(ids)
	win, second := cands[0], cands[1]
	why := "higher source rank"
	switch {
	case win.rank == second.rank && len(win.origins) != len(second.origins):
		why = "same rank, more sources"
	case win.rank == second.rank:
		why = "same rank and sources, lowest value"
	}
	reason := fmt.Sprintf("%s: %q from %s prevails over %s (%s)", g.predicate, win.value,
		joinOrigins(win.origins), strings.Join(losers, ", "), why)
	return Discrepancy{ID: DiscrepancyID(ids), Facts: ids, Resolved: win.value, Reason: reason}
}

func joinOrigins(origins []Origin) string {
	parts := make([]string, len(origins))
	for i, o := range origins {
		parts[i] = string(o)
	}
	return strings.Join(parts, "+")
}
