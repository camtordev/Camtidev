//go:build integration

package cli_test

import (
	"encoding/json"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/camtidev/internal/cli"
	"github.com/camtordev/camtidev/internal/execution"
	"github.com/camtordev/camtidev/internal/execution/executiontest"
	"github.com/camtordev/camtidev/internal/ingest"
	"github.com/camtordev/camtidev/internal/ingest/ingesttest"
	"github.com/camtordev/camtidev/internal/seed"
)

// fixtureRepo commits a copy of testdata/fixtures/<name> with config.yml, after edit changes it.
func fixtureRepo(t *testing.T, name, cfg string, edit func(dir string)) string {
	t.Helper()
	src := executiontest.Fixture(t, name)
	if edit != nil {
		edit(src)
	}
	r := ingesttest.NewRepo(t)
	require.NoError(t, filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, path)
		r.Write(filepath.ToSlash(rel), string(data))
		return nil
	}))
	r.Write(".camtidev/config.yml", cfg)
	r.Commit("fixture " + name)
	return r.Dir
}

// sandboxGenerate wires the CLI with the real ingest, execution and seed over a temporary cache.
func sandboxGenerate(t *testing.T, cache string) *harness {
	t.Helper()
	ing, err := ingest.New(ingest.Options{ToolVersion: "test-1"})
	require.NoError(t, err)
	h := newHarness(t)
	h.deps.Generator = cli.NewGenerator(cli.GeneratorDeps{
		Ingestor: ing, CacheDir: fixedCache(cache), Clock: fixedClock{time.Date(2026, 11, 1, 9, 0, 0, 0, time.UTC)},
		Runner: execution.New(execution.Deps{Patcher: executiontest.SessionPatcher()}), Seeder: seed.New(seed.Deps{}),
	})
	return h
}

type generateOut struct {
	Status    string               `json:"status"`
	Key       string               `json:"key"`
	Workspace string               `json:"workspace"`
	Questions []execution.Question `json:"questions"`
	Logs      string               `json:"logs"`
}

func decodeGenerate(t *testing.T, h *harness) generateOut {
	t.Helper()
	var out generateOut
	require.NoError(t, json.Unmarshal(h.stdout.Bytes(), &out), h.stdout.String())
	executiontest.RemoveProject(t, execution.ProjectName(out.Key))
	executiontest.RemoveImages(t, execution.ProjectName(out.Key))
	return out
}

const fincConfig = "version: 1\nllm: {provider: openai, model: m}\n"

// TestEJE04_3_NonInteractiveExitCode2: with --json and no terminal, a needed answer ends with exit
// code 2 and the question in the JSON output.
func TestEJE04_3_NonInteractiveExitCode2(t *testing.T) {
	repo := fixtureRepo(t, "f-inc", fincConfig, func(dir string) {
		path := filepath.Join(dir, ".env.example")
		data, err := os.ReadFile(path)
		require.NoError(t, err)
		edited := strings.Replace(string(data), "FINC_REQUIRED=\n", "FINC_REQUIRED=SUPPORT_EMAIL\nSUPPORT_EMAIL=\n", 1)
		require.NoError(t, os.WriteFile(path, []byte(edited), 0o600))
	})
	h := sandboxGenerate(t, t.TempDir())
	code := h.run("generate", "--path", repo, "--json")
	out := decodeGenerate(t, h)
	assert.Equal(t, cli.ExitTargetSystem, code, h.stderr.String())
	assert.Equal(t, "needs_answer", out.Status)
	require.Len(t, out.Questions, 1)
	assert.Equal(t, "env.SUPPORT_EMAIL", out.Questions[0].ID)
	assert.Contains(t, out.Questions[0].Error, "SUPPORT_EMAIL")
}

// TestEJE06_3_BrokenStartSavesLogsExitCode2: F-INC with its start broken: the logs of every
// container are saved and generate exits with code 2.
func TestEJE06_3_BrokenStartSavesLogsExitCode2(t *testing.T) {
	repo := fixtureRepo(t, "f-inc", fincConfig+"env:\n  FINC_BROKEN_START: \"1\"\n", nil)
	h := sandboxGenerate(t, t.TempDir())
	code := h.run("generate", "--path", repo, "--json")
	out := decodeGenerate(t, h)
	assert.Equal(t, cli.ExitTargetSystem, code)
	data, err := os.ReadFile(filepath.Join(out.Workspace, "execution", "logs", "app.log"))
	require.NoError(t, err)
	assert.Contains(t, string(data), "arranque roto")
}

// TestGenerateStartsSeedsAndStops: generate runs ingest, execution and seed, then removes the
// containers it started.
func TestGenerateStartsSeedsAndStops(t *testing.T) {
	repo := fixtureRepo(t, "f-inc", fincConfig, nil)
	h := sandboxGenerate(t, t.TempDir())
	code := h.run("generate", "--path", repo, "--json")
	out := decodeGenerate(t, h)
	require.Equal(t, cli.ExitOK, code, h.stderr.String())
	assert.Equal(t, "ok", out.Status)
	for _, f := range []string{"execution/recipe.yml", "execution/system.json", "seed/report.json", "seed/users.json"} {
		assert.FileExists(t, filepath.Join(out.Workspace, f))
	}
	ps, err := exec.Command("docker", "ps", "-q", "--filter",
		"label=com.docker.compose.project="+execution.ProjectName(out.Key)).Output()
	require.NoError(t, err)
	assert.Empty(t, strings.TrimSpace(string(ps)), "the sandbox is stopped at the end of generate")
}
