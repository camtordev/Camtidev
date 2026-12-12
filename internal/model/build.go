package model

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
)

// Input is what the sources produced: the entities, with references already expressed as IDs
// (see ScreenID and the other ID functions), and the claims about them.
type Input struct {
	// AnalysisKey is the key of the analysis.
	AnalysisKey string
	// Entities holds the entity collections; its Facts, Evidence and Discrepancies are ignored.
	// An empty ID is filled from the natural key.
	Entities Model
	// Claims are the assertions of every source.
	Claims []Claim
}

// Claim is one assertion of one source about an entity, with the evidence that backs it.
//
// Predicates applied to the entities: on a field, "type", "required", "options" (comma list),
// "rule:<kind>" (value: comma list of parameters) and "message:<kind>:<lang>"; on a screen,
// "title", "roles" (comma list of role IDs) and "tech_status"; on an action, "destructive" and
// "tech_status"; on an integration, "simulated" and "available". Other predicates are kept as
// facts of their subject.
type Claim struct {
	Subject   string
	Predicate string
	Value     string
	Origin    Origin
	// Evidence lists the resources; their IDs are filled from kind and reference.
	Evidence []Evidence
}

// ConfidenceOf derives the confidence of a value from the origins that assert it (CA-MOD-02.3):
// high for an observation or introspection, or for two distinct sources; medium for one OpenAPI
// or static source; low for the LLM extractor alone.
func ConfidenceOf(origins []Origin) Confidence {
	distinct := map[Origin]bool{}
	for _, o := range origins {
		if o.Rank() > 0 {
			distinct[o] = true
		}
	}
	switch {
	case distinct[OriginSandbox] || distinct[OriginIntrospection] || len(distinct) >= 2:
		return ConfidenceHigh
	case distinct[OriginOpenAPI] || distinct[OriginStatic]:
		return ConfidenceMedium
	default:
		return ConfidenceLow
	}
}

// builder is the default Builder.
type builder struct{ v *validator }

// NewBuilder returns the Builder that reconciles claims by source rank (HU-MOD-03).
func NewBuilder() (Builder, error) {
	v, err := newValidator()
	if err != nil {
		return nil, err
	}
	return &builder{v: v}, nil
}

// Build implements Builder.
func (b *builder) Build(ctx context.Context, in Input) (*Model, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("model: build: %w", err)
	}
	m := cloneEntities(in.Entities)
	m.SchemaVersion, m.AnalysisKey = SchemaVersion, in.AnalysisKey
	for i := range m.Screens {
		m.Screens[i].Method = strings.ToUpper(m.Screens[i].Method)
	}
	for _, k := range keysOf(m) {
		if *k.id == "" {
			*k.id = k.want()
		}
	}
	if err := addClaims(m, in.Claims); err != nil {
		return nil, err
	}
	if err := reconcile(m); err != nil {
		return nil, err
	}
	sortModel(m)
	if err := CheckIntegrity(m); err != nil {
		return nil, err
	}
	data, err := canonicalJSON(m)
	if err != nil {
		return nil, err
	}
	if err := check(b.v.model, "model", "", data); err != nil {
		return nil, err
	}
	return m, nil
}

// cloneEntities copies the entity collections so Build never changes its input.
func cloneEntities(e Model) *Model {
	return &Model{
		Components: slices.Clone(e.Components), Roles: slices.Clone(e.Roles),
		Screens: slices.Clone(e.Screens), States: slices.Clone(e.States),
		Elements: slices.Clone(e.Elements), Fields: slices.Clone(e.Fields), Rules: slices.Clone(e.Rules),
		Actions: slices.Clone(e.Actions), Transitions: slices.Clone(e.Transitions),
		Flows: slices.Clone(e.Flows), Integrations: slices.Clone(e.Integrations),
	}
}

// addClaims turns the claims into facts and evidence, merging repeated ones. A claim without
// evidence or with an unknown origin is rejected (CA-MOD-02.1).
func addClaims(m *Model, claims []Claim) error {
	evidence := map[string]Evidence{}
	facts := map[string]*Fact{}
	for _, cl := range claims {
		if len(cl.Evidence) == 0 || cl.Origin.Rank() == 0 {
			return fmt.Errorf("%w: %s %s=%q from %q", ErrNoEvidence, cl.Subject, cl.Predicate, cl.Value, cl.Origin)
		}
		id := FactID(cl.Subject, cl.Predicate, cl.Value, cl.Origin)
		f, ok := facts[id]
		if !ok {
			f = &Fact{ID: id, Subject: cl.Subject, Predicate: cl.Predicate, Value: cl.Value, Origin: cl.Origin}
			facts[id] = f
		}
		for _, ev := range cl.Evidence {
			ev.ID = EvidenceID(ev.Kind, ev.Ref)
			if prev, ok := evidence[ev.ID]; ok && prev != ev {
				return fmt.Errorf("%w: evidence %s %s declared twice with different content",
					ErrIntegrity, ev.Kind, ev.Ref)
			}
			evidence[ev.ID] = ev
			if !slices.Contains(f.Evidence, ev.ID) {
				f.Evidence = append(f.Evidence, ev.ID)
			}
		}
	}
	for _, ev := range evidence {
		m.Evidence = append(m.Evidence, ev)
	}
	for _, f := range facts {
		slices.Sort(f.Evidence)
		m.Facts = append(m.Facts, *f)
	}
	sortByID(m.Evidence, func(e Evidence) string { return e.ID })
	sortByID(m.Facts, func(e Fact) string { return e.ID })
	return nil
}

// sortModel sorts every collection by ID and every set of IDs.
func sortModel(m *Model) {
	sortByID(m.Components, func(e Component) string { return e.ID })
	sortByID(m.Roles, func(e Role) string { return e.ID })
	sortByID(m.Screens, func(e Screen) string { return e.ID })
	sortByID(m.States, func(e State) string { return e.ID })
	sortByID(m.Elements, func(e Element) string { return e.ID })
	sortByID(m.Fields, func(e Field) string { return e.ID })
	sortByID(m.Rules, func(e Rule) string { return e.ID })
	sortByID(m.Actions, func(e Action) string { return e.ID })
	sortByID(m.Transitions, func(e Transition) string { return e.ID })
	sortByID(m.Flows, func(e Flow) string { return e.ID })
	sortByID(m.Integrations, func(e Integration) string { return e.ID })
	sortByID(m.Evidence, func(e Evidence) string { return e.ID })
	sortByID(m.Facts, func(e Fact) string { return e.ID })
	sortByID(m.Discrepancies, func(e Discrepancy) string { return e.ID })
	for i := range m.Screens {
		m.Screens[i].Roles = sortedSet(m.Screens[i].Roles)
		m.Screens[i].Facts = sortedSet(m.Screens[i].Facts)
	}
	for i := range m.Fields {
		m.Fields[i].Rules = sortedSet(m.Fields[i].Rules)
		m.Fields[i].Facts = sortedSet(m.Fields[i].Facts)
	}
	for i := range m.Rules {
		m.Rules[i].Facts = sortedSet(m.Rules[i].Facts)
	}
	for i := range m.Actions {
		m.Actions[i].Facts = sortedSet(m.Actions[i].Facts)
	}
}

// sortedSet returns a sorted copy of a set of IDs without repetitions; nil stays nil.
func sortedSet(ids []string) []string {
	if ids == nil {
		return nil
	}
	out := slices.Clone(ids)
	slices.Sort(out)
	return slices.Compact(out)
}

func sortByID[T any](items []T, id func(T) string) {
	slices.SortStableFunc(items, func(a, b T) int { return cmp.Compare(id(a), id(b)) })
}
