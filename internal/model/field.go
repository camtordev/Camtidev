package model

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
)

// FieldDetail is what the agent may say about a field, each part with its evidence (CA-MOD-04.2).
type FieldDetail struct {
	ID       string
	Screen   string
	Name     string
	Type     Attribute
	Required Attribute
	Options  []string
	Rules    []RuleDetail
}

// Attribute is a reconciled value with the evidence of the facts that hold it.
type Attribute struct {
	Value    string
	Evidence []Evidence
}

// RuleDetail is a rule of a field with its evidence and messages.
type RuleDetail struct {
	ID       string
	Kind     RuleKind
	Params   []string
	Evidence []Evidence
	Messages []Message
}

// Message is an observed validation message in one language with its evidence.
type Message struct {
	Lang     string
	Text     string
	Evidence []Evidence
}

// FieldDetail implements Query. Only current facts back the answer: a fact that lost a
// reconciliation is kept in the model but never cited.
func (x *index) FieldDetail(field string) (FieldDetail, error) {
	f, ok := x.fields[field]
	if !ok {
		return FieldDetail{}, fmt.Errorf("%w: field %s", ErrNotFound, field)
	}
	if _, ok := x.visibleScreen(f.Screen); !ok {
		return FieldDetail{}, fmt.Errorf("%w: field %s", ErrNotFound, field)
	}
	d := FieldDetail{
		ID: f.ID, Screen: f.Screen, Name: f.Name, Options: slices.Clone(f.Options),
		Type:     Attribute{Value: f.DataType, Evidence: x.evidenceOf(f.Facts, is("type"))},
		Required: Attribute{Value: fmt.Sprint(f.Required), Evidence: x.evidenceOf(f.Facts, is("required"))},
	}
	for _, id := range f.Rules {
		r, ok := x.rules[id]
		if !ok {
			continue
		}
		rd := RuleDetail{
			ID: r.ID, Kind: r.Kind, Params: slices.Clone(r.Params),
			Evidence: x.evidenceOf(r.Facts, func(p string) bool { return !strings.HasPrefix(p, predMessage) }),
		}
		for _, lang := range sortedKeys(r.Messages) {
			pred := predMessage + string(r.Kind) + ":" + lang
			rd.Messages = append(rd.Messages, Message{
				Lang: lang, Text: r.Messages[lang], Evidence: x.evidenceOf(r.Facts, is(pred)),
			})
		}
		if r.Kind == RuleRequired {
			d.Required.Evidence = mergeEvidence(d.Required.Evidence, rd.Evidence)
		}
		d.Rules = append(d.Rules, rd)
	}
	slices.SortFunc(d.Rules, func(a, b RuleDetail) int { return cmp.Compare(a.ID, b.ID) })
	return d, nil
}

func is(predicate string) func(string) bool {
	return func(p string) bool { return p == predicate }
}

// evidenceOf returns the evidence of the current facts whose predicate matches, sorted by ID.
func (x *index) evidenceOf(facts []string, match func(string) bool) []Evidence {
	var out []Evidence
	for _, id := range facts {
		f, ok := x.facts[id]
		if !ok || f.Status != FactCurrent || !match(f.Predicate) {
			continue
		}
		for _, eid := range f.Evidence {
			if ev, ok := x.evidence[eid]; ok {
				out = mergeEvidence(out, []Evidence{ev})
			}
		}
	}
	return out
}

// mergeEvidence adds the evidence of b missing in a, keeping the result sorted by ID.
func mergeEvidence(a, b []Evidence) []Evidence {
	out := slices.Clone(a)
	for _, ev := range b {
		if !slices.ContainsFunc(out, func(e Evidence) bool { return e.ID == ev.ID }) {
			out = append(out, ev)
		}
	}
	slices.SortFunc(out, func(p, q Evidence) int { return cmp.Compare(p.ID, q.ID) })
	return out
}

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}
