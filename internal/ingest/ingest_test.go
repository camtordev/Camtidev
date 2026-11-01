package ingest_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/camtidev/internal/ingest"
)

func newIngestor(t *testing.T) *ingest.GitIngestor {
	t.Helper()
	ing, err := ingest.New(ingest.Options{ToolVersion: "test-1"})
	require.NoError(t, err)
	return ing
}

func TestNew(t *testing.T) {
	_, err := ingest.New(ingest.Options{})
	assert.ErrorIs(t, err, ingest.ErrInvalidSource)
}

func TestCLI03_NotAGitRepository(t *testing.T) {
	t.Run("T-CLI-03.4 folder without .git", func(t *testing.T) {
		dir := t.TempDir()
		t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(dir))
		require.NoError(t, os.WriteFile(filepath.Join(dir, "index.php"), []byte("<?php"), 0o600))
		_, err := newIngestor(t).Identify(context.Background(), ingest.Source{Path: dir})
		require.ErrorIs(t, err, ingest.ErrNotGitRepo)
		assert.Contains(t, err.Error(), dir)
	})
	t.Run("CA-CLI-03.4 missing folder", func(t *testing.T) {
		_, err := newIngestor(t).Identify(context.Background(),
			ingest.Source{Path: filepath.Join(t.TempDir(), "absent")})
		require.ErrorIs(t, err, ingest.ErrNotGitRepo)
	})
	t.Run("CA-CLI-03.4 empty path", func(t *testing.T) {
		_, err := newIngestor(t).Identify(context.Background(), ingest.Source{})
		require.ErrorIs(t, err, ingest.ErrInvalidSource)
	})
}

func TestArtifacts(t *testing.T) {
	stage := ingest.NewStage(newIngestor(t), ingest.Source{}, ingest.Identity{})
	assert.Equal(t, ingest.StageName, stage.Name())
	assert.Empty(t, stage.Inputs())
	assert.Equal(t, []string{"src", "source.json"},
		[]string{stage.Outputs()[0].Name, stage.Outputs()[1].Name})
	assert.Equal(t, "file:///a/b", ingest.NormalizeRepoID("/a/b/"))
}
