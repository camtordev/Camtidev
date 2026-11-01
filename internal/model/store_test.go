package model_test

import (
	"crypto/sha256"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/camtidev/internal/model"
	"github.com/camtordev/camtidev/internal/model/modeltest"
)

// T-MOD-05.1 (CA-MOD-05.1): the same analysis serialized twice gives identical hashes, for the
// whole document and for every stored file; no timestamps, LF only, round trip without loss.
func TestMOD05_1_SerializationIsByteIdentical(t *testing.T) {
	m := modeltest.FLAR(t)
	a, err := model.Encode(m)
	require.NoError(t, err)
	b, err := model.Encode(modeltest.FLAR(t))
	require.NoError(t, err)
	assert.Equal(t, sha256.Sum256(a), sha256.Sum256(b))
	assert.NotContains(t, string(a), "\r")
	assert.True(t, strings.HasSuffix(string(a), "}\n"))

	store, err := model.NewStore()
	require.NoError(t, err)
	d1, d2 := t.TempDir(), t.TempDir()
	require.NoError(t, store.Save(t.Context(), d1, m))
	require.NoError(t, store.Save(t.Context(), d2, m))
	entries, err := os.ReadDir(d1)
	require.NoError(t, err)
	assert.Len(t, entries, 15, "14 collections plus manifest.json")
	for _, e := range entries {
		x, err := os.ReadFile(filepath.Join(d1, e.Name()))
		require.NoError(t, err)
		y, err := os.ReadFile(filepath.Join(d2, e.Name()))
		require.NoError(t, err)
		assert.Equal(t, sha256.Sum256(x), sha256.Sum256(y), e.Name())
	}
	loaded, err := store.Load(t.Context(), d1)
	require.NoError(t, err)
	c, err := model.Encode(loaded)
	require.NoError(t, err)
	assert.Equal(t, string(a), string(c), "store round trip keeps every byte")
}

// T-MOD-05.1 (CA-MOD-05.1): Build of the same input in another order gives identical bytes.
func TestMOD05_1_BuildIsDeterministic(t *testing.T) {
	x := newTiny()
	extra := model.Screen{Route: "/customers", Method: "get", TechStatus: model.TechOK,
		Visibility: model.VisibilityVisible}
	in := model.Input{AnalysisKey: "k", Entities: x.entities(extra), Claims: x.maxLengthClaims()}
	a, err := model.Encode(build(t, in))
	require.NoError(t, err)
	rev := model.Input{AnalysisKey: "k", Entities: x.entities(extra), Claims: x.maxLengthClaims()}
	rev.Entities.Screens[0], rev.Entities.Screens[1] = rev.Entities.Screens[1], rev.Entities.Screens[0]
	rev.Claims[0], rev.Claims[1] = rev.Claims[1], rev.Claims[0]
	b, err := model.Encode(build(t, rev))
	require.NoError(t, err)
	assert.Equal(t, sha256.Sum256(a), sha256.Sum256(b))
}

// T-MOD-05.2 is deferred (D-04): it regenerates F-LAR after changing one view. This U test covers
// CA-MOD-05.2 on the builder: changing one screen keeps the IDs of the others; changing a natural
// key changes only that ID.
func TestMOD05_2_UnchangedNaturalKeysKeepIDs(t *testing.T) {
	x := newTiny()
	extra := model.Screen{Route: "/customers", Method: "GET", Title: "Clientes", TechStatus: model.TechOK,
		Visibility: model.VisibilityVisible}
	before := build(t, model.Input{Entities: x.entities(extra), Claims: x.maxLengthClaims()})

	changed := x.entities(extra)
	changed.Screens[1].Title = "Lista de clientes"
	changed.Screens[1].Descriptions = map[string]string{"es": "Todos los clientes."}
	after := build(t, model.Input{Entities: changed, Claims: x.maxLengthClaims()})
	assert.Equal(t, idsOf(before), idsOf(after), "a changed title keeps every ID")

	moved := x.entities(extra)
	moved.Screens[1].Route = "/clients"
	after = build(t, model.Input{Entities: moved, Claims: x.maxLengthClaims()})
	assert.Contains(t, screenIDs(after), model.ScreenID("/clients", "GET"))
	assert.Contains(t, screenIDs(after), x.screen, "the form keeps its ID")
	assert.NotContains(t, screenIDs(after), model.ScreenID("/customers", "GET"))
	assert.Equal(t, "scr_", model.ScreenID("/customers", "GET")[:4])
	assert.Len(t, model.ScreenID("/customers", "GET"), 16)
}

// T-MOD-05.3 (CA-MOD-05.3): one new screen and one removed screen give exactly those two changes.
func TestMOD05_3_DiffAddedAndRemoved(t *testing.T) {
	old := modeltest.FLAR(t)
	next := modeltest.FLAR(t)
	removed := modeltest.ScreenID(t, old, "/users")
	var screens []model.Screen
	for _, s := range next.Screens {
		if s.ID != removed {
			screens = append(screens, s)
		}
	}
	added := model.Screen{Route: "/reports", Method: "GET", TechStatus: model.TechOK,
		Visibility: model.VisibilityVisible}
	added.ID = model.ScreenID(added.Route, added.Method)
	next.Screens = append(screens, added)

	changes, err := model.Compare(old, next)
	require.NoError(t, err)
	assert.Equal(t, []model.Change{
		{Kind: model.ChangeAdded, Collection: "screens", ID: added.ID},
		{Kind: model.ChangeRemoved, Collection: "screens", ID: removed},
	}, sortedChanges(changes))

	next = modeltest.FLAR(t)
	next.Screens[0].Title = "Otro"
	changes, err = model.Compare(old, next)
	require.NoError(t, err)
	modified := model.Change{Kind: model.ChangeModified, Collection: "screens", ID: next.Screens[0].ID}
	assert.Equal(t, []model.Change{modified}, changes)
	changes, err = model.Compare(old, modeltest.FLAR(t))
	require.NoError(t, err)
	assert.Empty(t, changes)
}

// A stored file changed after Save is detected by its hash in manifest.json.
func TestStoreDetectsCorruption(t *testing.T) {
	store, err := model.NewStore()
	require.NoError(t, err)
	dir := t.TempDir()
	require.NoError(t, store.Save(t.Context(), dir, modeltest.FLAR(t)))
	path := filepath.Join(dir, "screens.json")
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(path, append(data, ' '), 0o644))
	_, err = store.Load(t.Context(), dir)
	assert.ErrorIs(t, err, model.ErrCorrupt)
}

func sortedChanges(c []model.Change) []model.Change {
	if len(c) == 2 && c[0].Kind == model.ChangeRemoved {
		c[0], c[1] = c[1], c[0]
	}
	return c
}

func screenIDs(m *model.Model) []string {
	var out []string
	for _, s := range m.Screens {
		out = append(out, s.ID)
	}
	return out
}

func idsOf(m *model.Model) []string {
	out := screenIDs(m)
	for _, s := range m.States {
		out = append(out, s.ID)
	}
	for _, f := range m.Fields {
		out = append(out, f.ID)
	}
	for _, r := range m.Rules {
		out = append(out, r.ID)
	}
	for _, f := range m.Facts {
		out = append(out, f.ID)
	}
	return out
}
