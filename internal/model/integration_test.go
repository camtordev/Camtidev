//go:build integration

package model_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/camtidev/internal/model"
	"github.com/camtordev/camtidev/internal/model/modeltest"
)

// T-MOD-02.2 (CA-MOD-02.2): every evidence of the hand-made F-LAR model resolves to an existing
// resource of every kind used, also after a round trip through the Store.
func TestMOD02_2_FLAREvidenceResolves(t *testing.T) {
	m := modeltest.FLAR(t)
	res := modeltest.FLARResources(t)
	require.NoError(t, model.VerifyEvidence(t.Context(), m, res))

	kinds := map[model.EvidenceKind]int{}
	for _, ev := range m.Evidence {
		kinds[ev.Kind]++
	}
	for _, k := range []model.EvidenceKind{
		model.EvidenceCode, model.EvidenceScreenshot, model.EvidenceNetwork, model.EvidenceIntrospection,
	} {
		assert.Positive(t, kinds[k], "the fixture uses evidence of kind %s", k)
	}
	for _, f := range m.Facts {
		assert.NotEmpty(t, f.Evidence, f.ID)
		assert.Positive(t, f.Origin.Rank(), f.ID)
	}

	store, err := model.NewStore()
	require.NoError(t, err)
	dir := t.TempDir()
	require.NoError(t, store.Save(t.Context(), dir, m))
	require.NoError(t, model.WriteEvidenceIndex(t.Context(), dir, res.Index))
	loaded, err := store.Load(t.Context(), dir)
	require.NoError(t, err)
	idx, err := model.ReadEvidenceIndex(t.Context(), dir)
	require.NoError(t, err)
	res.Index = idx
	assert.NoError(t, model.VerifyEvidence(t.Context(), loaded, res))
}
