//go:build integration

package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/camtidev/internal/cli"
	"github.com/camtordev/camtidev/internal/config"
	"github.com/camtordev/camtidev/internal/ingest"
	"github.com/camtordev/camtidev/internal/ingest/ingesttest"
	"github.com/camtordev/camtidev/internal/pipeline"
)

type fixedClock struct{ t time.Time }

func (c fixedClock) Now() time.Time { return c.t }

// realGenerate wires the CLI with the real ingest, config and pipeline over a temporary cache.
func realGenerate(t *testing.T, cache string) *harness {
	t.Helper()
	ing, err := ingest.New(ingest.Options{ToolVersion: "test-1"})
	require.NoError(t, err)
	h := newHarness(t)
	h.deps.Generator = cli.NewGenerator(cli.GeneratorDeps{
		Ingestor: ing, CacheDir: fixedCache(cache), Clock: fixedClock{time.Date(2026, 11, 1, 9, 0, 0, 0, time.UTC)},
	})
	h.deps.Status = cli.WorkspaceStatus{CacheDir: fixedCache(cache)}
	return h
}

func identityIn(t *testing.T, cache string) (ingest.Identity, string) {
	t.Helper()
	dirs, err := filepath.Glob(filepath.Join(cache, "camtidev", "*", "ingest", ingest.IdentityFileName))
	require.NoError(t, err)
	require.Len(t, dirs, 1)
	data, err := os.ReadFile(dirs[0])
	require.NoError(t, err)
	var id ingest.Identity
	require.NoError(t, json.Unmarshal(data, &id))
	return id, filepath.Dir(dirs[0])
}

func TestGenerateLocalRepo(t *testing.T) {
	r := ingesttest.NewRepo(t)
	r.Write("app/routes.php", "<?php // v1\n")
	r.Write(".camtidev/config.yml", "version: 1\nllm: {provider: openai, model: m}\n")
	r.Write(".env", "APP_KEY=secret\n")
	r.Write(".gitignore", ".env\n")
	sha := r.Commit("initial")
	r.Write("app/routes.php", "<?php // uncommitted\n")
	before := r.State()
	cache := t.TempDir()
	h := realGenerate(t, cache)

	t.Run("T-CLI-03.2 generate on the current state with a change", func(t *testing.T) {
		require.Equal(t, cli.ExitOK, h.run("generate", "--path", r.Dir), h.stderr.String())
		assert.Contains(t, h.stdout.String(), "no reproducible")
		id, dir := identityIn(t, cache)
		assert.False(t, id.Reproducible)
		assert.Equal(t, sha, id.SHA)
		data, err := os.ReadFile(filepath.Join(dir, "src", "app", "routes.php"))
		require.NoError(t, err)
		assert.Equal(t, "<?php // uncommitted\n", string(data))
		assert.NoFileExists(t, filepath.Join(dir, "src", ".env"))
	})
	t.Run("CA-ING-01.1 the full pipeline leaves the repository unchanged", func(t *testing.T) {
		assert.Equal(t, before, r.State())
	})
	t.Run("status reads run.json of the run", func(t *testing.T) {
		require.Equal(t, cli.ExitOK, h.run("status", "--json"), h.stderr.String())
		var st pipeline.RunStatus
		require.NoError(t, json.Unmarshal(h.stdout.Bytes(), &st))
		require.Len(t, st.Stages, 1)
		assert.Equal(t, pipeline.StateCompleted, st.Stages[0].State)
		id, _ := identityIn(t, cache)
		assert.Equal(t, id.Key, st.AnalysisKey)
	})
	t.Run("CA-ING-03.1 a second run reuses the same key and skips the stage", func(t *testing.T) {
		h.deps.Interactive = true
		require.Equal(t, cli.ExitOK, h.run("generate", "--path", r.Dir), h.stderr.String())
		assert.Contains(t, h.stderr.String(), "ingest (en caché)")
		_, _ = identityIn(t, cache)
	})
}

func TestGenerateCommitRef(t *testing.T) {
	t.Run("CA-CLI-03.1 generate --ref copies that commit", func(t *testing.T) {
		r := ingesttest.NewRepo(t)
		r.Write("index.php", "v1")
		sha := r.Commit("v1")
		r.Write("index.php", "v2")
		r.Commit("v2")
		cache := t.TempDir()
		h := realGenerate(t, cache)
		require.Equal(t, cli.ExitOK, h.run("generate", "--path", r.Dir, "--ref", sha), h.stderr.String())
		id, dir := identityIn(t, cache)
		assert.True(t, id.Reproducible)
		assert.Equal(t, ingest.ModeCommit, id.Mode)
		data, err := os.ReadFile(filepath.Join(dir, "src", "index.php"))
		require.NoError(t, err)
		assert.Equal(t, "v1", string(data))
	})
}

func TestGenerateInvalidConfigIntegration(t *testing.T) {
	t.Run("T-CLI-04.2 an invalid config.yml creates no workspace", func(t *testing.T) {
		r := ingesttest.NewRepo(t)
		r.Write(config.Dir+"/"+config.FileName, "version: 1\nllm: {provider: nope, model: m}\n")
		r.Commit("initial")
		cache := t.TempDir()
		h := realGenerate(t, cache)
		assert.Equal(t, cli.ExitUsage, h.run("generate", "--path", r.Dir))
		assert.Contains(t, h.stderr.String(), "línea 2, campo llm.provider")
		entries, err := os.ReadDir(cache)
		require.NoError(t, err)
		assert.Empty(t, entries)
	})
}
