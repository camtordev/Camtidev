package model_test

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/camtidev/internal/model"
)

// T-MOD-03.1 (CA-MOD-03.1): static says maxLength 50, the observation says 100: the final value is
// 100 and both evidences stay in the model, linked to the rule.
func TestMOD03_1_HigherRankPrevails(t *testing.T) {
	x := newTiny()
	m := build(t, model.Input{Entities: x.entities(), Claims: x.maxLengthClaims()})

	require.Len(t, m.Rules, 1)
	rule := m.Rules[0]
	assert.Equal(t, model.RuleMaxLength, rule.Kind)
	assert.Equal(t, []string{"100"}, rule.Params)
	assert.Equal(t, model.RuleID(x.field, model.RuleMaxLength, []string{"100"}), rule.ID)
	assert.Equal(t, []string{rule.ID}, m.Fields[0].Rules)

	facts := factsOf(m, x.field, "rule:maxLength")
	require.Len(t, facts, 2)
	status := map[string]model.FactStatus{}
	var evidence []string
	for _, f := range facts {
		status[f.Value] = f.Status
		evidence = append(evidence, f.Evidence...)
		assert.Contains(t, rule.Facts, f.ID, "both facts stay linked to the rule")
	}
	assert.Equal(t, map[string]model.FactStatus{"100": model.FactCurrent, "50": model.FactConflict}, status)
	require.Len(t, m.Evidence, 2)
	for _, ev := range m.Evidence {
		assert.Contains(t, evidence, ev.ID)
	}
	assert.ElementsMatch(t, []model.EvidenceKind{model.EvidenceCode, model.EvidenceScreenshot},
		[]model.EvidenceKind{m.Evidence[0].Kind, m.Evidence[1].Kind})
}

// T-MOD-03.2 (CA-MOD-03.2): the same contradiction is listed as a discrepancy for the dev.
func TestMOD03_2_DiscrepancyListed(t *testing.T) {
	x := newTiny()
	m := build(t, model.Input{Entities: x.entities(), Claims: x.maxLengthClaims()})

	require.Len(t, m.Discrepancies, 1)
	d := m.Discrepancies[0]
	facts := factsOf(m, x.field, "rule:maxLength")
	ids := []string{facts[0].ID, facts[1].ID}
	slices.Sort(ids)
	assert.Equal(t, ids, d.Facts)
	assert.Equal(t, "100", d.Resolved)
	assert.Equal(t, model.DiscrepancyID(ids), d.ID)
	assert.Contains(t, d.Reason, "sandbox")
	assert.Contains(t, d.Reason, "static")
}

// CA-MOD-03.1: the result never depends on the order of the claims, and ties between sources of
// the same rank resolve by a fixed rule.
func TestMOD03_ReconciliationIsOrderIndependent(t *testing.T) {
	x := newTiny()
	claims := x.maxLengthClaims()
	claims = append(claims, model.Claim{
		Subject: x.field, Predicate: "rule:maxLength", Value: "80", Origin: model.OriginLLM,
		Evidence: []model.Evidence{codeEvidence("resources/views/customers/create.blade.php:6")},
	})
	want, err := model.Encode(build(t, model.Input{Entities: x.entities(), Claims: claims}))
	require.NoError(t, err)
	slices.Reverse(claims)
	got, err := model.Encode(build(t, model.Input{Entities: x.entities(), Claims: claims}))
	require.NoError(t, err)
	assert.Equal(t, string(want), string(got))

	tie := []model.Claim{
		{Subject: x.field, Predicate: "type", Value: "text", Origin: model.OriginStatic,
			Evidence: []model.Evidence{codeEvidence("a.php:1")}},
		{Subject: x.field, Predicate: "type", Value: "email", Origin: model.OriginStatic,
			Evidence: []model.Evidence{codeEvidence("b.php:1")}},
		{Subject: x.field, Predicate: "type", Value: "email", Origin: model.OriginLLM,
			Evidence: []model.Evidence{codeEvidence("c.php:1")}},
	}
	m := build(t, model.Input{Entities: x.entities(), Claims: tie})
	assert.Equal(t, "email", m.Fields[0].DataType, "same rank: more sources win")
	require.Len(t, m.Discrepancies, 1)
	assert.Contains(t, m.Discrepancies[0].Reason, "more sources")
}

// Messages, requiredness and screen roles are applied from their facts; Build never changes its
// input.
func TestMOD03_AppliesPredicates(t *testing.T) {
	x := newTiny()
	ev := []model.Evidence{shotEvidence(x.state)}
	admin := model.RoleID("admin")
	in := model.Input{Entities: x.entities(), Claims: []model.Claim{
		{Subject: x.field, Predicate: "rule:required", Origin: model.OriginSandbox, Evidence: ev},
		{Subject: x.field, Predicate: "message:required:es", Value: "Obligatorio.", Origin: model.OriginSandbox,
			Evidence: ev},
		{Subject: x.screen, Predicate: "roles", Value: x.role, Origin: model.OriginSandbox, Evidence: ev},
	}}
	in.Entities.Roles = append(in.Entities.Roles, model.Role{Name: "admin"})
	in.Entities.Screens[0].Roles = []string{admin}
	m := build(t, in)
	require.Len(t, m.Rules, 1)
	assert.Equal(t, map[string]string{"es": "Obligatorio."}, m.Rules[0].Messages)
	assert.Len(t, m.Rules[0].Facts, 2)
	assert.True(t, m.Fields[0].Required)
	assert.Equal(t, []string{x.role}, m.Screens[0].Roles)
	assert.Equal(t, []string{admin}, in.Entities.Screens[0].Roles, "input unchanged")

	bad := model.Input{Entities: x.entities(), Claims: []model.Claim{
		{Subject: x.field, Predicate: "message:email:es", Value: "x", Origin: model.OriginSandbox, Evidence: ev},
	}}
	b, err := model.NewBuilder()
	require.NoError(t, err)
	_, err = b.Build(t.Context(), bad)
	assert.ErrorIs(t, err, model.ErrIntegrity, "a message needs its rule")
}
