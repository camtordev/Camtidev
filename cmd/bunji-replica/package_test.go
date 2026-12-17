package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/manifest"
	"github.com/camtordev/bunji/internal/model"
	"github.com/camtordev/bunji/internal/model/modeltest"
)

// T-EMP-01.3 (start of the replica): a package with one changed byte in its model does not start.
func TestEMP01_3_AlteredPackageDoesNotStart(t *testing.T) {
	pkg := t.TempDir()
	store, err := model.NewStore()
	require.NoError(t, err)
	require.NoError(t, store.Save(context.Background(), filepath.Join(pkg, "model"), modeltest.FLAR(t)))
	require.NoError(t, os.MkdirAll(filepath.Join(pkg, "data"), 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(pkg, "data", "bunji.sql"), []byte("select 1;"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(pkg, "compose.yml"), []byte("services: {}\n"), 0o600))
	img := []manifest.Image{{Service: "bunji-replica", Ref: "sha256:abc"}}
	_, err = manifest.Seal(pkg, manifest.Manifest{Version: "v", ToolVersion: "t", ProjectSHA: "p",
		Components: []manifest.Component{
			{Name: manifest.ComponentSystemImages, Images: []manifest.Image{{Service: "web", Ref: "sha256:def"}}},
			{Name: manifest.ComponentReplica, Images: img}, {Name: manifest.ComponentAgent, Images: img},
			{Name: manifest.ComponentModel, Paths: []string{"model"}},
			{Name: manifest.ComponentData, Paths: []string{"data"}},
			{Name: manifest.ComponentConfig, Paths: []string{"compose.yml"}}}})
	require.NoError(t, err)
	_, err = manifest.Verify(pkg)
	require.NoError(t, err)

	path := filepath.Join(pkg, "model", model.ManifestFileName)
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	data[len(data)-2] ^= 1
	require.NoError(t, os.WriteFile(path, data, 0o600))

	e, _, errb := testEnv(nil)
	cfg := writeConfig(t, "version: 1\n")
	assert.Equal(t, 1, run(context.Background(), []string{"serve", "--package", pkg, "--upstream", "http://app:80",
		"--listen", "127.0.0.1:0", "--config", cfg}, e))
	assert.Contains(t, errb.String(), "integrity")
	assert.Contains(t, errb.String(), manifest.ComponentModel)
}
