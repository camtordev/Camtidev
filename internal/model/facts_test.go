package model_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/camtidev/internal/model"
	"github.com/camtordev/camtidev/internal/model/modeltest"
)

// T-MOD-02.1 (CA-MOD-02.1): inserting a fact without evidence, or without a known origin, is
// rejected.
func TestMOD02_1_FactWithoutEvidenceRejected(t *testing.T) {
	x := newTiny()
	b, err := model.NewBuilder()
	require.NoError(t, err)
	for name, cl := range map[string]model.Claim{
		"no evidence": {Subject: x.field, Predicate: "type", Value: "email", Origin: model.OriginStatic},
		"no origin": {Subject: x.field, Predicate: "type", Value: "email",
			Evidence: []model.Evidence{codeEvidence("resources/views/customers/create.blade.php:6")}},
	} {
		t.Run(name, func(t *testing.T) {
			m, err := b.Build(t.Context(), model.Input{Entities: x.entities(), Claims: []model.Claim{cl}})
			require.ErrorIs(t, err, model.ErrNoEvidence)
			assert.Nil(t, m)
		})
	}
}

// T-MOD-02.1 (CA-MOD-02.1): a stored fact with an empty evidence list is rejected on read and write.
func TestMOD02_1_StoredFactWithoutEvidenceRejected(t *testing.T) {
	m := modeltest.FLAR(t)
	m.Facts[0].Evidence = []string{}
	_, err := model.Encode(m)
	var ve *model.ValidationError
	require.ErrorAs(t, err, &ve)
	assert.Contains(t, issuePaths(ve), "/facts/0/evidence")
	assert.ErrorIs(t, model.CheckIntegrity(m), model.ErrIntegrity)
}

// T-MOD-02.3 (CA-MOD-02.3): the same fact from static analysis is medium; adding the observation
// raises it to high.
func TestMOD02_3_ConfidenceRisesWithObservation(t *testing.T) {
	x := newTiny()
	static := model.Claim{
		Subject: x.field, Predicate: "type", Value: "email", Origin: model.OriginStatic,
		Evidence: []model.Evidence{codeEvidence("resources/views/customers/create.blade.php:6")},
	}
	observed := model.Claim{
		Subject: x.field, Predicate: "type", Value: "email", Origin: model.OriginSandbox,
		Evidence: []model.Evidence{shotEvidence(x.state)},
	}
	before := build(t, model.Input{Entities: x.entities(), Claims: []model.Claim{static}})
	facts := factsOf(before, x.field, "type")
	require.Len(t, facts, 1)
	assert.Equal(t, model.ConfidenceMedium, facts[0].Confidence)

	after := build(t, model.Input{Entities: x.entities(), Claims: []model.Claim{static, observed}})
	facts = factsOf(after, x.field, "type")
	require.Len(t, facts, 2)
	for _, f := range facts {
		assert.Equal(t, model.ConfidenceHigh, f.Confidence, f.Origin)
		assert.Equal(t, model.FactCurrent, f.Status)
	}
	assert.Equal(t, "email", after.Fields[0].DataType)
	assert.Empty(t, after.Discrepancies)
}

// CA-MOD-02.3: confidence by source rank and number of confirming sources.
func TestMOD02_3_ConfidenceTable(t *testing.T) {
	cases := []struct {
		origins []model.Origin
		want    model.Confidence
	}{
		{[]model.Origin{model.OriginSandbox}, model.ConfidenceHigh},
		{[]model.Origin{model.OriginIntrospection}, model.ConfidenceHigh},
		{[]model.Origin{model.OriginOpenAPI}, model.ConfidenceMedium},
		{[]model.Origin{model.OriginStatic}, model.ConfidenceMedium},
		{[]model.Origin{model.OriginStatic, model.OriginStatic}, model.ConfidenceMedium},
		{[]model.Origin{model.OriginStatic, model.OriginLLM}, model.ConfidenceHigh},
		{[]model.Origin{model.OriginLLM}, model.ConfidenceLow},
		{nil, model.ConfidenceLow},
	}
	for _, c := range cases {
		assert.Equal(t, c.want, model.ConfidenceOf(c.origins), "%v", c.origins)
	}
}

// CA-MOD-02.2: an evidence that points to a missing file, a line beyond the end, a path outside its
// root or a screenshot with another hash is reported.
func TestMOD02_2_UnresolvedEvidenceReported(t *testing.T) {
	m := modeltest.FLAR(t)
	res := modeltest.FLARResources(t)
	cases := map[string]func(*model.Resources, *model.Evidence){
		"missing file": func(_ *model.Resources, e *model.Evidence) {
			e.Kind, e.Ref = model.EvidenceCode, "nope.php:1"
		},
		"line beyond end": func(_ *model.Resources, e *model.Evidence) {
			e.Kind, e.Ref, e.Hash = model.EvidenceCode, "routes/web.php:999", ""
		},
		"outside root": func(_ *model.Resources, e *model.Evidence) {
			e.Kind, e.Ref, e.Hash = model.EvidenceCode, "../model.json:1", ""
		},
		"screenshot hash": func(r *model.Resources, e *model.Evidence) {
			r.Index.Screenshots = map[string]string{e.Ref: "sha256:" + hex64("0")}
			e.Kind, e.Hash = model.EvidenceScreenshot, ""
		},
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			cm := *m
			cm.Evidence = []model.Evidence{shotEvidence(m.States[0].ID)}
			r := res
			mutate(&r, &cm.Evidence[0])
			assert.ErrorIs(t, model.VerifyEvidence(t.Context(), &cm, r), model.ErrUnresolvedEvidence)
		})
	}
}

// CA-MOD-02.2: a network record whose content changed no longer matches its hash.
func TestMOD02_2_NetworkHashChecked(t *testing.T) {
	m := modeltest.FLAR(t)
	res := modeltest.FLARResources(t)
	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "network"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "network", "req-0003.json"), []byte("{}"), 0o644))
	res.EvidenceDir = dir
	cm := *m
	for _, ev := range m.Evidence {
		if ev.Kind == model.EvidenceNetwork && ev.Ref == "req-0003" {
			cm.Evidence = []model.Evidence{ev}
		}
	}
	require.Len(t, cm.Evidence, 1)
	assert.ErrorIs(t, model.VerifyEvidence(t.Context(), &cm, res), model.ErrUnresolvedEvidence)
}
