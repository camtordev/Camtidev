package synth_test

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/seed/synth"
)

// tableOf returns a table with a foreign key to each one of refs: "parent" for one that is required, "parent?" for one
// that is not.
func tableOf(name string, refs ...string) synth.Table {
	t := synth.Table{Name: name, PK: []string{"id"}, Columns: []synth.Column{{Name: "id", Type: "integer"}}}
	for _, ref := range refs {
		optional := ref[len(ref)-1] == '?'
		if optional {
			ref = ref[:len(ref)-1]
		}
		t.Columns = append(t.Columns, synth.Column{Name: ref + "_id", Type: "integer", Nullable: optional})
		t.FKs = append(t.FKs, synth.FK{Column: ref + "_id", RefTable: ref, RefColumn: "id"})
	}
	return t
}

// CA-DAT-03.2: a cycle is broken at one of its own keys, once, and the tables that only depend on it wait for it with
// their keys whole. Before, a table outside of the cycle was chosen for ever (FitPlan).
func TestDAT03_2_CycleWithTablesThatDependOnIt(t *testing.T) {
	order, deferred, err := synth.Order(synth.Schema{Tables: []synth.Table{
		tableOf("completions", "diets?", "sheets?"), tableOf("diets", "sheets"),
		tableOf("recommendations", "sheets?", "users"),
		tableOf("sheets", "recommendations?", "users"), tableOf("users")}})

	require.NoError(t, err)
	require.Len(t, deferred, 1)
	assert.Contains(t, []string{"recommendations", "sheets"}, deferred[0].Table)
	assert.Contains(t, []string{"recommendations", "sheets"}, deferred[0].RefTable)
	assert.Less(t, slices.Index(order, "sheets"), slices.Index(order, "diets"))
	assert.Less(t, slices.Index(order, "diets"), slices.Index(order, "completions"))
	assert.Len(t, order, 5)

	_, deferred, err = synth.Order(synth.Schema{Tables: []synth.Table{tableOf("a", "b?", "c?"), tableOf("b", "a"),
		tableOf("c", "a")}})
	require.NoError(t, err)
	assert.Len(t, deferred, 2, "two cycles")

	_, _, err = synth.Order(synth.Schema{Tables: []synth.Table{tableOf("a", "b"), tableOf("b", "a"),
		tableOf("c", "a?")}})
	assert.ErrorIs(t, err, synth.ErrCycle)
}
