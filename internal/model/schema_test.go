package model_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/camtidev/internal/model"
	"github.com/camtordev/camtidev/internal/model/modeltest"
)

// T-MOD-01.1 (CA-MOD-01.1): a fact without a required field fails on write with the field path,
// and nothing is written.
func TestMOD01_1_InvalidFactReportsFieldPath(t *testing.T) {
	m := modeltest.FLAR(t)
	m.Facts[0].Origin = ""
	_, err := model.Encode(m)
	var ve *model.ValidationError
	require.ErrorAs(t, err, &ve)
	assert.ErrorIs(t, err, model.ErrInvalid)
	assert.Contains(t, issuePaths(ve), "/facts/0/origin")

	store, err := model.NewStore()
	require.NoError(t, err)
	dir := filepath.Join(t.TempDir(), "model")
	err = store.Save(t.Context(), dir, m)
	require.ErrorAs(t, err, &ve)
	assert.Contains(t, issuePaths(ve), "/facts/0/origin")
	assert.Contains(t, err.Error(), "/facts/0/origin")
	assert.NoDirExists(t, dir, "an invalid model writes nothing")
}

// T-MOD-01.1 (CA-MOD-01.1): a missing property is reported with its own path.
func TestMOD01_1_MissingPropertyPath(t *testing.T) {
	var doc map[string]any
	require.NoError(t, json.Unmarshal(modeltest.FLARBytes(t), &doc))
	delete(doc["facts"].([]any)[2].(map[string]any), "subject")
	data, err := json.Marshal(doc)
	require.NoError(t, err)
	_, err = model.Decode(data)
	var ve *model.ValidationError
	require.ErrorAs(t, err, &ve)
	assert.Equal(t, []string{"/facts/2/subject"}, issuePaths(ve))
}

// T-MOD-01.2 (CA-MOD-01.2): the hand-made F-LAR model declares its schema version.
func TestMOD01_2_FLARDeclaresSchemaVersion(t *testing.T) {
	m := modeltest.FLAR(t)
	assert.Equal(t, model.SchemaVersion, m.SchemaVersion)
	require.NoError(t, model.CheckIntegrity(m))

	store, err := model.NewStore()
	require.NoError(t, err)
	dir := t.TempDir()
	require.NoError(t, store.Save(t.Context(), dir, m))
	loaded, err := store.Load(t.Context(), dir)
	require.NoError(t, err)
	assert.Equal(t, model.SchemaVersion, loaded.SchemaVersion)
}

// T-MOD-01.3 (CA-MOD-01.3): a model with a future major version is reported and not used, both as
// a document and as a stored directory.
func TestMOD01_3_FutureMajorRejected(t *testing.T) {
	m := modeltest.FLAR(t)
	m.SchemaVersion = "2.0.0"
	data, err := json.Marshal(m)
	require.NoError(t, err)
	got, err := model.Decode(data)
	require.ErrorIs(t, err, model.ErrIncompatibleVersion)
	assert.Nil(t, got)
	assert.Contains(t, err.Error(), "2.0.0")

	store, err := model.NewStore()
	require.NoError(t, err)
	dir := t.TempDir()
	m.SchemaVersion = model.SchemaVersion
	require.NoError(t, store.Save(t.Context(), dir, m))
	rewriteManifestVersion(t, dir, "2.1.0")
	got, err = store.Load(t.Context(), dir)
	require.ErrorIs(t, err, model.ErrIncompatibleVersion)
	assert.Nil(t, got)
}

// CA-MOD-01.3: a newer minor of the same major is accepted; another major is not.
func TestMOD01_3_VersionCompatibility(t *testing.T) {
	assert.NoError(t, model.CheckVersion("1.0.0"))
	assert.NoError(t, model.CheckVersion("1.7.2"))
	for _, v := range []string{"2.0.0", "0.9.0", "1.0", "x.y.z"} {
		assert.ErrorIs(t, model.CheckVersion(v), model.ErrIncompatibleVersion, v)
	}
}

// The embedded schemas are copies of schemas/model.
func TestSchemasMatchPublished(t *testing.T) {
	for name, embedded := range model.Schemas() {
		published, err := os.ReadFile(filepath.Join("..", "..", "schemas", "model", name))
		require.NoError(t, err)
		assert.Equal(t, string(published), string(embedded),
			"internal/model/%s must be a copy of schemas/model/%s", name, name)
	}
}

func issuePaths(ve *model.ValidationError) []string {
	var out []string
	for _, is := range ve.Issues {
		out = append(out, is.Path)
	}
	return out
}

func rewriteManifestVersion(t *testing.T, dir, version string) {
	t.Helper()
	path := filepath.Join(dir, model.ManifestFileName)
	raw, err := os.ReadFile(path)
	require.NoError(t, err)
	var man model.Manifest
	require.NoError(t, json.Unmarshal(raw, &man))
	man.SchemaVersion = version
	raw, err = json.Marshal(man)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(path, raw, 0o644))
}
