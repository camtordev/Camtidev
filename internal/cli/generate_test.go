package cli_test

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/camtidev/internal/cli"
	"github.com/camtordev/camtidev/internal/cli/clitest"
	"github.com/camtordev/camtidev/internal/config"
	"github.com/camtordev/camtidev/internal/ingest"
	"github.com/camtordev/camtidev/internal/pipeline"
)

// projectWithConfig returns a folder whose .camtidev/config.yml holds content.
func projectWithConfig(t *testing.T, content string) string {
	t.Helper()
	root := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(root, config.Dir), 0o750))
	require.NoError(t, os.WriteFile(config.Path(root), []byte(content), 0o600))
	return root
}

func generated(reproducible bool) cli.GenerateResult {
	return cli.GenerateResult{
		Identity:  ingest.Identity{Key: "k123", SHA: "abc123", Reproducible: reproducible},
		Workspace: "/cache/camtidev/k123",
	}
}

func TestCLI04_InvalidConfigStartsNoStage(t *testing.T) {
	t.Run("T-CLI-04.2 invalid type on line 7 names line and field; no stage started", func(t *testing.T) {
		root := projectWithConfig(t, "version: 1\nllm:\n  provider: openai\n  model: m\nbudget:\n"+
			"  stage_tokens: {}\n  run_tokens: many\n")
		stub := &clitest.GeneratorStub{Result: generated(true)}
		h := newHarness(t)
		h.deps.Generator = stub
		assert.Equal(t, cli.ExitUsage, h.run("generate", "--path", root))
		assert.Contains(t, h.stderr.String(), "línea 7")
		assert.Contains(t, h.stderr.String(), "budget.run_tokens")
		assert.Contains(t, h.stderr.String(), "no se inició ninguna etapa")
		assert.Empty(t, stub.Requests, "no stage may start")
	})
}

func TestCLI04_UnknownFieldWarnsAndContinues(t *testing.T) {
	t.Run("T-CLI-04.3 foo: 1 warns naming foo; exit code 0", func(t *testing.T) {
		root := projectWithConfig(t, "version: 1\nllm: {provider: openai, model: m}\nfoo: 1\n")
		stub := &clitest.GeneratorStub{Result: generated(true)}
		h := newHarness(t)
		h.deps.Generator = stub
		assert.Equal(t, cli.ExitOK, h.run("generate", "--path", root), h.stderr.String())
		assert.Contains(t, h.stderr.String(), `campo desconocido "foo"`)
		assert.Contains(t, h.stderr.String(), "línea 3")
		assert.Len(t, stub.Requests, 1)
	})
}

func TestCLI04_SecretWarns(t *testing.T) {
	t.Run("T-CLI-04.4 sk- value gives a secret warning", func(t *testing.T) {
		root := projectWithConfig(t, "version: 1\nllm: {provider: openai, model: m}\nenv:\n  KEY: sk-live-abcdef123\n")
		stub := &clitest.GeneratorStub{Result: generated(true)}
		h := newHarness(t)
		h.deps.Generator = stub
		assert.Equal(t, cli.ExitOK, h.run("generate", "--path", root), h.stderr.String())
		assert.Contains(t, h.stderr.String(), "parece un secreto; no lo versiones")
		assert.Contains(t, h.stderr.String(), "env.KEY")
		assert.NotContains(t, h.stderr.String()+h.stdout.String(), "sk-live-abcdef123")
	})
}

func TestCLI04_ValuesReachTheRun(t *testing.T) {
	t.Run("CA-CLI-04.1 config values are passed to the generator", func(t *testing.T) {
		root := projectWithConfig(t, "version: 1\nlanguage: en\nllm: {provider: openai, model: big}\n"+
			"exclude_paths: [/logout]\n")
		stub := &clitest.GeneratorStub{Result: generated(true)}
		h := newHarness(t)
		h.deps.Generator = stub
		require.Equal(t, cli.ExitOK, h.run("generate", "--path", root, "--ref", "v1"), h.stderr.String())
		require.Len(t, stub.Requests, 1)
		req := stub.Requests[0]
		assert.Equal(t, root, req.Path)
		assert.Equal(t, "v1", req.Ref)
		assert.Equal(t, "big", req.Config.LLM.Model)
		assert.Equal(t, []string{"/logout"}, req.Config.ExcludePaths)
		assert.Contains(t, h.stdout.String(), "Análisis k123 · commit abc123 · reproducible")
		assert.Contains(t, h.stdout.String(), "/cache/camtidev/k123")
	})
	t.Run("without config.yml the defaults are used", func(t *testing.T) {
		stub := &clitest.GeneratorStub{Result: generated(false)}
		h := newHarness(t)
		h.deps.Generator = stub
		require.Equal(t, cli.ExitOK, h.run("generate", "--path", t.TempDir()), h.stderr.String())
		assert.Equal(t, config.Default(), stub.Requests[0].Config)
		assert.Contains(t, h.stdout.String(), "no reproducible")
		assert.Empty(t, h.stderr.String())
	})
}

func TestCLI03_NotGitExit(t *testing.T) {
	t.Run("T-CLI-03.4 folder without .git: exit code != 0 and clear message", func(t *testing.T) {
		dir := t.TempDir()
		t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(dir))
		cache := t.TempDir()
		ing, err := ingest.New(ingest.Options{ToolVersion: "test"})
		require.NoError(t, err)
		h := newHarness(t)
		h.deps.Generator = cli.NewGenerator(cli.GeneratorDeps{
			Ingestor: ing, CacheDir: func() (string, error) { return cache, nil },
		})
		assert.Equal(t, cli.ExitUsage, h.run("generate", "--path", dir))
		assert.Contains(t, h.stderr.String(), dir+" no es la raíz de un repositorio git")
		entries, err := os.ReadDir(cache)
		require.NoError(t, err)
		assert.Empty(t, entries, "no workspace is created")
	})
}

func TestGenerateErrors(t *testing.T) {
	tests := []struct {
		name, ref string
		err       error
		contains  string
	}{
		{"unknown reference", "v9", fmt.Errorf("x: %w", ingest.ErrUnknownRef), `la referencia "v9" no existe`},
		{"invalid reference", "-x", fmt.Errorf("x: %w", ingest.ErrInvalidSource), `la referencia "-x" no existe`},
		{"source changed", "", fmt.Errorf("x: %w", ingest.ErrChanged), "el proyecto cambió"},
		{"other failure", "", fmt.Errorf("x: %w", pipeline.ErrStageFailed), "stage failed"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t)
			h.deps.Generator = &clitest.GeneratorStub{Err: tc.err}
			args := []string{"generate", "--path", t.TempDir()}
			if tc.ref != "" {
				args = append(args, "--ref="+tc.ref)
			}
			assert.Equal(t, cli.ExitUsage, h.run(args...))
			assert.Contains(t, h.stderr.String(), tc.contains)
		})
	}
}

func TestGenerateProgress(t *testing.T) {
	t.Run("CA-CLI-05.4 generate prints the stage in course on a terminal", func(t *testing.T) {
		t0 := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)
		stub := &clitest.GeneratorStub{Result: generated(true), Events: []pipeline.Event{
			{Kind: pipeline.EventStageStarted, Stage: "ingest", Time: t0},
			{Kind: pipeline.EventStageFinished, Stage: "ingest", Time: t0.Add(time.Second)},
		}}
		h := newHarness(t)
		h.deps.Generator, h.deps.Interactive = stub, true
		require.Equal(t, cli.ExitOK, h.run("generate", "--path", t.TempDir()))
		assert.Contains(t, h.stderr.String(), "▶ ingest…")
		assert.Contains(t, h.stderr.String(), "✓ ingest (1000 ms)")
	})
}
