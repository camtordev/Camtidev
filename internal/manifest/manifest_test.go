package manifest_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/manifest"
)

func samplePackage(t *testing.T) (string, manifest.Manifest) {
	t.Helper()
	dir := t.TempDir()
	for name, body := range map[string]string{"model/model.json": `{"a":1}`, "model/evidence/x.png": "png",
		"data/bunji.sql": "create table t();", "compose.yml": "services: {}\n", "recipe.yml": "version: 1\n"} {
		p := filepath.Join(dir, filepath.FromSlash(name))
		require.NoError(t, os.MkdirAll(filepath.Dir(p), 0o750))
		require.NoError(t, os.WriteFile(p, []byte(body), 0o600))
	}
	replica := manifest.Image{Service: "bunji-replica", Ref: "sha256:abc"}
	m := manifest.Manifest{Version: manifest.Version("0123456789abcdef0123", "0.4.0"), ToolVersion: "0.4.0",
		ProjectSHA: "0123456789abcdef0123", Components: []manifest.Component{
			{Name: manifest.ComponentSystemImages, Images: []manifest.Image{
				{Service: "web", Ref: "bunji/web@sha256:1111"}, {Service: "db", Ref: "postgres@sha256:2222"}}},
			{Name: manifest.ComponentReplica, Images: []manifest.Image{replica}},
			{Name: manifest.ComponentAgent, Images: []manifest.Image{replica}, Note: "inside the replica server"},
			{Name: manifest.ComponentModel, Paths: []string{"model"}},
			{Name: manifest.ComponentData, Paths: []string{"data"}},
			{Name: manifest.ComponentConfig, Paths: []string{"compose.yml", "recipe.yml"}},
		}}
	return dir, m
}

// T-EMP-01.2: the version combines the project SHA and the tool version; every file component has a hash.
func TestEMP01_2_ManifestVersionAndHashes(t *testing.T) {
	dir, m := samplePackage(t)
	sealed, err := manifest.Seal(dir, m)
	require.NoError(t, err)
	got, err := manifest.Read(dir)
	require.NoError(t, err)
	assert.Equal(t, sealed, got)
	assert.Equal(t, "0123456789ab-0.4.0", got.Version)
	names := map[string]bool{}
	for _, c := range got.Components {
		names[c.Name] = true
		if len(c.Paths) > 0 {
			assert.Len(t, c.SHA256, 64, c.Name)
		} else {
			assert.NotEmpty(t, c.Images, c.Name)
		}
	}
	for _, r := range manifest.Required {
		assert.True(t, names[r], r)
	}
	_, err = manifest.Verify(dir)
	assert.NoError(t, err)
}

// T-EMP-01.3 (U part): a changed byte in the model fails the verification and names the component.
func TestEMP01_3_ChangedByteFailsVerification(t *testing.T) {
	dir, m := samplePackage(t)
	_, err := manifest.Seal(dir, m)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "model", "model.json"), []byte(`{"a":2}`), 0o600))
	_, err = manifest.Verify(dir)
	require.ErrorIs(t, err, manifest.ErrIntegrity)
	assert.Contains(t, err.Error(), manifest.ComponentModel)
}

func TestManifestRejectsTagsAndMissingComponents(t *testing.T) {
	dir, m := samplePackage(t)
	m.Components[0].Images[0].Ref = "bunji/web:latest"
	_, err := manifest.Seal(dir, m)
	assert.ErrorIs(t, err, manifest.ErrInvalid)

	dir, m = samplePackage(t)
	m.Components = m.Components[1:]
	_, err = manifest.Seal(dir, m)
	assert.ErrorIs(t, err, manifest.ErrInvalid)

	_, err = manifest.Read(t.TempDir())
	assert.ErrorIs(t, err, manifest.ErrInvalid)
}

func TestHashIgnoresWalkOrderButNotNames(t *testing.T) {
	dir, _ := samplePackage(t)
	h1, err := manifest.Hash(dir, []string{"compose.yml", "recipe.yml"})
	require.NoError(t, err)
	h2, err := manifest.Hash(dir, []string{"recipe.yml", "compose.yml"})
	require.NoError(t, err)
	assert.Equal(t, h1, h2)
	require.NoError(t, os.Rename(filepath.Join(dir, "recipe.yml"), filepath.Join(dir, "recipe2.yml")))
	h3, err := manifest.Hash(dir, []string{"compose.yml", "recipe2.yml"})
	require.NoError(t, err)
	assert.NotEqual(t, h1, h3)
}
