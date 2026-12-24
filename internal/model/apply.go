package model

import (
	"fmt"
	"strings"
)

// entityIndex finds entities by ID to apply reconciled values to them.
type entityIndex struct {
	m            *Model
	screens      map[string]int
	fields       map[string]int
	rules        map[string]int
	actions      map[string]int
	integrations map[string]int
}

func newEntityIndex(m *Model) *entityIndex {
	return &entityIndex{
		m:            m,
		screens:      positions(m.Screens, func(e Screen) string { return e.ID }),
		fields:       positions(m.Fields, func(e Field) string { return e.ID }),
		rules:        positions(m.Rules, func(e Rule) string { return e.ID }),
		actions:      positions(m.Actions, func(e Action) string { return e.ID }),
		integrations: positions(m.Integrations, func(e Integration) string { return e.ID }),
	}
}

func positions[T any](items []T, id func(T) string) map[string]int {
	out := make(map[string]int, len(items))
	for i, it := range items {
		out[id(it)] = i
	}
	return out
}

func factIDs(g group) []string {
	ids := make([]string, len(g.facts))
	for i, f := range g.facts {
		ids[i] = f.ID
	}
	return ids
}

// apply sets the reconciled value of a group on its subject and links the facts to it. A subject
// that is not in the model is left to CheckIntegrity.
func (x *entityIndex) apply(g group, value string) error {
	if i, ok := x.screens[g.subject]; ok {
		return x.applyScreen(&x.m.Screens[i], g, value)
	}
	if i, ok := x.fields[g.subject]; ok {
		return x.applyField(&x.m.Fields[i], g, value)
	}
	if i, ok := x.rules[g.subject]; ok {
		r := &x.m.Rules[i]
		r.Facts = append(r.Facts, factIDs(g)...)
		return nil
	}
	if i, ok := x.actions[g.subject]; ok {
		return x.applyAction(&x.m.Actions[i], g, value)
	}
	if i, ok := x.integrations[g.subject]; ok {
		return applyIntegration(&x.m.Integrations[i], g, value)
	}
	return nil
}

func (x *entityIndex) applyScreen(s *Screen, g group, value string) error {
	s.Facts = append(s.Facts, factIDs(g)...)
	switch g.predicate {
	case "title":
		s.Title = value
	case "roles":
		s.Roles = splitList(value)
	case "tech_status":
		s.TechStatus = TechStatus(value)
	}
	return nil
}

func (x *entityIndex) applyAction(a *Action, g group, value string) error {
	a.Facts = append(a.Facts, factIDs(g)...)
	switch g.predicate {
	case "destructive":
		b, err := parseBool(g, value)
		a.Destructive = b
		return err
	case "tech_status":
		a.TechStatus = TechStatus(value)
	}
	return nil
}

func applyIntegration(it *Integration, g group, value string) error {
	var err error
	switch g.predicate {
	case "simulated":
		it.Simulated, err = parseBool(g, value)
	case "available":
		it.Available, err = parseBool(g, value)
	}
	return err
}

func (x *entityIndex) applyField(f *Field, g group, value string) error {
	switch {
	case strings.HasPrefix(g.predicate, predRule):
		x.applyRule(f, RuleKind(strings.TrimPrefix(g.predicate, predRule)), g, value)
		return nil
	case strings.HasPrefix(g.predicate, predMessage):
		return x.applyMessage(f, g, value)
	}
	f.Facts = append(f.Facts, factIDs(g)...)
	var err error
	switch g.predicate {
	case "type":
		f.DataType = value
	case "required":
		f.Required, err = parseBool(g, value)
	case "options":
		f.Options = splitList(value)
	}
	return err
}

// applyRule creates the rule of the reconciled value, or reuses it, and links every fact of the
// group to it: the losing facts stay as evidence (CA-MOD-03.1).
func (x *entityIndex) applyRule(f *Field, kind RuleKind, g group, value string) {
	params := splitList(value)
	if (kind == RuleCustom || kind == RulePattern) && value != "" {
		params = []string{value} // "accept:jpg,png" and "a{2,}" are one value with a comma
	}
	id := RuleID(f.ID, kind, params)
	i, ok := x.rules[id]
	if !ok {
		i = len(x.m.Rules)
		x.m.Rules = append(x.m.Rules, Rule{ID: id, Field: f.ID, Kind: kind, Params: params})
		x.rules[id] = i
	}
	x.m.Rules[i].Facts = append(x.m.Rules[i].Facts, factIDs(g)...)
}

// applyMessage stores the message of "message:<kind>:<lang>" on the rule of that kind.
func (x *entityIndex) applyMessage(f *Field, g group, value string) error {
	kind, lang, ok := strings.Cut(strings.TrimPrefix(g.predicate, predMessage), ":")
	if !ok || lang == "" {
		return fmt.Errorf("%w: %s: predicate %q is not message:<kind>:<lang>", ErrIntegrity, f.ID, g.predicate)
	}
	for i := range x.m.Rules {
		r := &x.m.Rules[i]
		if r.Field != f.ID || r.Kind != RuleKind(kind) {
			continue
		}
		if r.Messages == nil {
			r.Messages = map[string]string{}
		}
		r.Messages[lang] = value
		r.Facts = append(r.Facts, factIDs(g)...)
		return nil
	}
	return fmt.Errorf("%w: %s: message for rule %q that the field does not have", ErrIntegrity, f.ID, kind)
}

// finish lists the rules of every field and marks a field with a required rule as required.
func (x *entityIndex) finish() {
	for i := range x.m.Fields {
		f := &x.m.Fields[i]
		f.Rules = nil
		for _, r := range x.m.Rules {
			if r.Field != f.ID {
				continue
			}
			f.Rules = append(f.Rules, r.ID)
			if r.Kind == RuleRequired {
				f.Required = true
			}
		}
	}
}

func parseBool(g group, value string) (bool, error) {
	switch value {
	case "true":
		return true, nil
	case "false":
		return false, nil
	default:
		return false, fmt.Errorf("%w: %s %s: %q is not true or false", ErrIntegrity, g.subject, g.predicate, value)
	}
}

// splitList splits a comma list; "" is the empty list.
func splitList(value string) []string {
	if value == "" {
		return nil
	}
	return strings.Split(value, ",")
}
