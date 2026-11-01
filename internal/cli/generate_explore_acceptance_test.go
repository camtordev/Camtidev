//go:build acceptance

package cli_test

import (
	"context"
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
	"github.com/camtordev/camtidev/internal/explore"
	"github.com/camtordev/camtidev/internal/explore/chrome"
	"github.com/camtordev/camtidev/internal/explore/chrome/chrometest"
	"github.com/camtordev/camtidev/internal/ingest"
	"github.com/camtordev/camtidev/internal/ingest/ingesttest"
	"github.com/camtordev/camtidev/internal/model"
	"github.com/camtordev/camtidev/internal/seed"
)

type acceptanceClock struct{ t time.Time }

func (c acceptanceClock) Now() time.Time { return c.t }

// demoRepo commits a copy of F-DEMO, with its config.yml, to a new git repository.
func demoRepo(t *testing.T) string {
	t.Helper()
	src := executiontest.Fixture(t, "f-demo")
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
	r.Commit("fixture f-demo")
	return r.Dir
}

// TestGenerateExploresAndSavesModel: generate on F-DEMO runs ingest, execution, seed, explore and
// model; the sandbox stays up during the exploration and every container is removed at the end.
func TestGenerateExploresAndSavesModel(t *testing.T) {
	ing, err := ingest.New(ingest.Options{ToolVersion: "test-1"})
	require.NoError(t, err)
	cache := t.TempDir()
	h := newHarness(t)
	h.deps.Generator = cli.NewGenerator(cli.GeneratorDeps{
		Ingestor: ing, CacheDir: func() (string, error) { return cache, nil },
		Clock:  acceptanceClock{time.Date(2026, 11, 1, 9, 0, 0, 0, time.UTC)},
		Runner: execution.New(execution.Deps{Patcher: executiontest.SessionPatcher()}), Seeder: seed.New(seed.Deps{}),
		Launcher: chrometest.Launcher(chrome.Options{}),
	})
	code := h.run("generate", "--path", demoRepo(t), "--json")
	var out struct{ Key, Workspace string }
	require.NoError(t, json.Unmarshal(h.stdout.Bytes(), &out), h.stdout.String()+h.stderr.String())
	executiontest.RemoveProject(t, execution.ProjectName(out.Key))
	executiontest.RemoveImages(t, execution.ProjectName(out.Key))
	require.Equal(t, cli.ExitOK, code, h.stderr.String()+h.stdout.String())

	var rep explore.Report
	data, err := os.ReadFile(filepath.Join(out.Workspace, explore.StageName, explore.ReportFile))
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(data, &rep))
	require.Len(t, rep.Logins, 2)
	for _, l := range rep.Logins {
		assert.True(t, l.OK, "%+v", l)
	}
	store, err := model.NewStore()
	require.NoError(t, err)
	m, err := store.Load(context.Background(), filepath.Join(out.Workspace, "model"))
	require.NoError(t, err)
	assert.Equal(t, out.Key, m.AnalysisKey)
	assert.NotEmpty(t, m.Screens)
	assert.NotEmpty(t, m.Transitions)
	assert.FileExists(t, filepath.Join(out.Workspace, "model", model.EvidenceIndexFileName))
	for _, rr := range rep.Routes {
		t.Logf("route %s %s %v", rr.Route, rr.Status, rr.Access)
	}
	t.Logf("model: %d screens, %d states, %d elements, %d fields, %d actions, %d transitions, %d facts",
		len(m.Screens), len(m.States), len(m.Elements), len(m.Fields), len(m.Actions), len(m.Transitions), len(m.Facts))

	project := execution.ProjectName(out.Key)
	ps, err := exec.Command("docker", "ps", "-aq", "--filter", "label=com.docker.compose.project="+project).Output()
	require.NoError(t, err)
	assert.Empty(t, strings.TrimSpace(string(ps)), "the sandbox is stopped at the end of generate")
	// A browser left on the sandbox network would keep the network alive after compose down.
	nets, err := exec.Command("docker", "network", "ls", "-q", "--filter", "name=^"+project+"_default$").Output()
	require.NoError(t, err)
	assert.Empty(t, strings.TrimSpace(string(nets)), "the browser left the sandbox network")
}
