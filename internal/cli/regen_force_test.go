package cli_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/cli"
	"github.com/camtordev/bunji/internal/cli/clitest"
	"github.com/camtordev/bunji/internal/ingest"
	"github.com/camtordev/bunji/internal/model"
	"github.com/camtordev/bunji/internal/pipeline"
	"github.com/camtordev/bunji/internal/regen"
)

// TestREG01_2_ForceFlag: generate --force asks for a regeneration that ignores the cache (CA-REG-01.2).
func TestREG01_2_ForceFlag(t *testing.T) {
	root := projectWithConfig(t, "version: 1\nllm: {provider: openai, model: m}\n")
	stub := &clitest.GeneratorStub{Result: generated(true)}
	h := newHarness(t)
	h.deps.Generator = stub
	require.Equal(t, cli.ExitOK, h.run("generate", "--path", root, "--force"), h.stderr.String())
	require.Len(t, stub.Requests, 1)
	assert.True(t, stub.Requests[0].Force)

	require.Equal(t, cli.ExitOK, h.run("generate", "--path", root), h.stderr.String())
	assert.False(t, stub.Requests[1].Force)
}

// TestREG01_SameKeyReusesForceRuns: a second run of the same commit reuses the ingest; --force runs it again.
func TestREG01_SameKeyReusesForceRuns(t *testing.T) {
	repo := gitRepo(t)
	cache := t.TempDir()
	ing, err := ingest.New(ingest.Options{ToolVersion: "test"})
	require.NoError(t, err)
	gen := cli.NewGenerator(cli.GeneratorDeps{Ingestor: ing, CacheDir: func() (string, error) { return cache, nil }})

	run := func(force bool) (cli.GenerateResult, []pipeline.EventKind) {
		var kinds []pipeline.EventKind
		res, err := gen.Generate(t.Context(), cli.GenerateRequest{Path: repo, Force: force,
			Events: pipeline.EventFunc(func(e pipeline.Event) { kinds = append(kinds, e.Kind) })})
		require.NoError(t, err)
		return res, kinds
	}
	first, _ := run(false)
	second, kinds := run(false)
	assert.Equal(t, first.Identity.Key, second.Identity.Key)
	assert.Contains(t, kinds, pipeline.EventStageSkipped)
	assert.NotContains(t, kinds, pipeline.EventStageStarted)

	_, kinds = run(true)
	assert.Contains(t, kinds, pipeline.EventStageStarted)
	assert.NotContains(t, kinds, pipeline.EventStageSkipped)
}

// gitRepo returns a repository with one commit.
func gitRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "index.html"), []byte("<h1>hi</h1>"), 0o600))
	for _, args := range [][]string{{"init", "-q"}, {"add", "."},
		{"-c", "user.email=t@example.com", "-c", "user.name=t", "commit", "-q", "-m", "init"}} {
		cmd := exec.CommandContext(t.Context(), "git", args...)
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		require.NoError(t, err, string(out))
	}
	return dir
}

// T-REG-04.1 (U, CLI): generate prints the summary of the changes since the previous analysis, and --json
// carries the full list.
func TestREG04_1_GeneratePrintsTheChanges(t *testing.T) {
	root := projectWithConfig(t, "version: 1\nllm: {provider: openai, model: m}\n")
	res := generated(true)
	res.Changes = &regen.Changes{FormatVersion: 1, Previous: "old123", Items: []regen.ModelChange{
		{Kind: model.ChangeAdded, Collection: regen.CollectionFields, ID: "fld_1",
			Label: "GET /customers/create · phone"},
		{Kind: model.ChangeAdded, Collection: regen.CollectionRules, ID: "rul_1", Label: "phone · required"},
	}}
	h := newHarness(t)
	h.deps.Generator = &clitest.GeneratorStub{Result: res}
	require.Equal(t, cli.ExitOK, h.run("generate", "--path", root), h.stderr.String())
	out := h.stdout.String()
	assert.Contains(t, out, "Cambios desde el análisis old123: 2")
	assert.Contains(t, out, "Campos: 1 agregados, 0 eliminados, 0 modificados")
	assert.Contains(t, out, "Validaciones: 1 agregados, 0 eliminados, 0 modificados")
	assert.NotContains(t, out, "Pantallas:")

	h = newHarness(t)
	h.deps.Generator = &clitest.GeneratorStub{Result: res}
	require.Equal(t, cli.ExitOK, h.run("generate", "--path", root, "--json"), h.stderr.String())
	assert.Contains(t, h.stdout.String(), `"label": "GET /customers/create · phone"`)
}
