package model

import (
	"strconv"
	"strings"
)

// keyed is one entity seen through its ID and natural key.
type keyed struct {
	id     *string
	prefix string
	parts  []string
}

func (k keyed) want() string { return newID(k.prefix, k.parts...) }

func (k keyed) natural() string { return k.prefix + strings.Join(k.parts, keySep) }

// keysOf lists every entity of m with a pointer to its ID and its natural key.
func keysOf(m *Model) []keyed {
	var out []keyed
	add := func(id *string, prefix string, parts ...string) {
		out = append(out, keyed{id: id, prefix: prefix, parts: parts})
	}
	for i := range m.Components {
		e := &m.Components[i]
		add(&e.ID, PrefixComponent, e.Path)
	}
	for i := range m.Roles {
		e := &m.Roles[i]
		add(&e.ID, PrefixRole, e.Name)
	}
	for i := range m.Screens {
		e := &m.Screens[i]
		add(&e.ID, PrefixScreen, e.Route, strings.ToUpper(e.Method))
	}
	for i := range m.States {
		e := &m.States[i]
		add(&e.ID, PrefixState, e.Screen, string(e.Kind), e.Fingerprint)
	}
	for i := range m.Elements {
		e := &m.Elements[i]
		add(&e.ID, PrefixElement, e.State, e.AccessibleRole, e.AccessibleName, strconv.Itoa(e.Ordinal))
	}
	for i := range m.Fields {
		e := &m.Fields[i]
		add(&e.ID, PrefixField, e.Screen, e.Name)
	}
	for i := range m.Rules {
		e := &m.Rules[i]
		add(&e.ID, PrefixRule, e.Field, string(e.Kind), strings.Join(e.Params, ","))
	}
	for i := range m.Actions {
		e := &m.Actions[i]
		add(&e.ID, PrefixAction, e.Element, string(e.Kind))
	}
	return append(out, graphKeysOf(m)...)
}

func graphKeysOf(m *Model) []keyed {
	var out []keyed
	add := func(id *string, prefix string, parts ...string) {
		out = append(out, keyed{id: id, prefix: prefix, parts: parts})
	}
	for i := range m.Transitions {
		e := &m.Transitions[i]
		add(&e.ID, PrefixTransition, e.From, e.Action, e.To, e.Role)
	}
	for i := range m.Flows {
		e := &m.Flows[i]
		add(&e.ID, PrefixFlow, e.Role, strings.Join(e.Transitions, ","))
	}
	for i := range m.Integrations {
		e := &m.Integrations[i]
		add(&e.ID, PrefixIntegration, e.Host, string(e.Kind))
	}
	for i := range m.Evidence {
		e := &m.Evidence[i]
		add(&e.ID, PrefixEvidence, string(e.Kind), e.Ref)
	}
	for i := range m.Facts {
		e := &m.Facts[i]
		add(&e.ID, PrefixFact, e.Subject, e.Predicate, e.Value, string(e.Origin))
	}
	for i := range m.Discrepancies {
		e := &m.Discrepancies[i]
		add(&e.ID, PrefixDiscrepancy, sortedJoin(e.Facts))
	}
	return out
}
