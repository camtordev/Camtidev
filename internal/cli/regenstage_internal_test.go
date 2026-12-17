package cli

import (
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/analysis"
	"github.com/camtordev/bunji/internal/model"
	"github.com/camtordev/bunji/internal/pipeline"
	"github.com/camtordev/bunji/internal/regen"
)

const createView = "resources/views/customers/create.blade.php"

func gitRun(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git",
		append([]string{"-c", "user.email=t@example.com", "-c", "user.name=t"}, args...)...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, string(out))
	return strings.TrimSpace(string(out))
}

func writeText(t *testing.T, path, data string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o750))
	require.NoError(t, os.WriteFile(path, []byte(data), 0o600))
}

// regenRepo is a git repository with two commits; the second changes the customer form.
func regenRepo(t *testing.T) (dir, first, second string) {
	t.Helper()
	dir = t.TempDir()
	writeText(t, filepath.Join(dir, createView), "<form></form>")
	writeText(t, filepath.Join(dir, "composer.json"), "{}")
	gitRun(t, dir, "init", "-q")
	gitRun(t, dir, "add", ".")
	gitRun(t, dir, "commit", "-q", "-m", "one")
	first = gitRun(t, dir, "rev-parse", "HEAD")
	writeText(t, filepath.Join(dir, createView), "<form><input name=phone></form>")
	gitRun(t, dir, "commit", "-q", "-am", "two")
	second = gitRun(t, dir, "rev-parse", "HEAD")
	return dir, first, second
}

// flarModelDir saves the model of the F-LAR fixture as the model folder of a previous analysis.
func flarModelDir(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile("../../testdata/fixtures/f-lar/model.json")
	require.NoError(t, err)
	var m model.Model
	require.NoError(t, json.Unmarshal(data, &m))
	store, err := model.NewStore()
	require.NoError(t, err)
	dir := filepath.Join(t.TempDir(), "model")
	require.NoError(t, store.Save(context.Background(), dir, &m))
	return dir
}

func planOf(t *testing.T, s regenStage) (regen.Plan, string) {
	t.Helper()
	ws, err := pipeline.NewWorkspace(filepath.Join(t.TempDir(), "k"))
	require.NoError(t, err)
	dir := ws.StageDir(regen.StageName)
	require.NoError(t, os.MkdirAll(dir, 0o750))
	require.NoError(t, s.Run(context.Background(), pipeline.StageEnv{Dir: dir,
		Logger: slog.New(slog.DiscardHandler), Workspace: ws}))
	p, err := regen.ReadPlan(filepath.Join(dir, regen.PlanFileName))
	require.NoError(t, err)
	return p, filepath.Join(dir, regen.PreviousDirName)
}

// T-REG-02.1 (U, stage): a commit that changes the customer form plans only the customer screens and copies
// the previous model, which the model stage merges.
func TestREG02_1_StagePlansThePartialRegeneration(t *testing.T) {
	repo, first, second := regenRepo(t)
	p, prev := planOf(t, regenStage{repo: repo, sha: second, previous: &regen.Entry{SHA: first, Key: "old"},
		prevDir: flarModelDir(t)})
	assert.False(t, p.Full)
	assert.Equal(t, "old", p.Previous)
	assert.Equal(t, []string{createView}, p.Changed)
	assert.Equal(t, []string{"/customers", "/customers/create", "/customers/{customer}"}, p.Routes)
	_, err := os.Stat(filepath.Join(prev, model.ManifestFileName))
	require.NoError(t, err, "the previous model is copied for the merge")
}

// Uncommitted changes are compared with the working tree.
func TestREG02_1_StageSeesUncommittedChanges(t *testing.T) {
	repo, first, _ := regenRepo(t)
	gitRun(t, repo, "reset", "-q", "--soft", first)
	p, _ := planOf(t, regenStage{repo: repo, sha: first, dirty: true, previous: &regen.Entry{SHA: first, Key: "old"},
		prevDir: flarModelDir(t)})
	assert.False(t, p.Full)
	assert.Equal(t, []string{createView}, p.Changed)
}

// Every doubt gives a full plan; the previous model is still copied when there is one, for the report of
// changes (HU-REG-04).
func TestREG02_StageFullPlans(t *testing.T) {
	repo, first, second := regenRepo(t)
	prevModel := flarModelDir(t)
	entry := &regen.Entry{SHA: first, Key: "old"}
	cases := map[string]struct {
		stage  regenStage
		reason string
		copied bool
	}{
		"forced": {regenStage{repo: repo, sha: second, previous: entry, prevDir: prevModel, force: true},
			regen.ReasonForced, true},
		"first": {regenStage{repo: repo, sha: second}, regen.ReasonNoPrevious, false},
		"model gone": {regenStage{repo: repo, sha: second, previous: entry, prevDir: t.TempDir()},
			regen.ReasonNoPrevious, false},
		"remote": {regenStage{sha: second, previous: entry, prevDir: prevModel}, regen.ReasonNoDiff, true},
		"unknown sha": {regenStage{repo: repo, sha: second, previous: &regen.Entry{SHA: "deadbeef", Key: "old"},
			prevDir: prevModel}, regen.ReasonNoDiff, true},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			p, prev := planOf(t, c.stage)
			assert.True(t, p.Full)
			assert.Equal(t, c.reason, p.Reason)
			entries, err := os.ReadDir(prev)
			require.NoError(t, err)
			assert.Equal(t, c.copied, len(entries) > 0)
			assert.Equal(t, c.copied, p.Previous == "old")
		})
	}
	writeText(t, filepath.Join(repo, "composer.json"), `{"require":{}}`)
	gitRun(t, repo, "commit", "-q", "-am", "three")
	third := gitRun(t, repo, "rev-parse", "HEAD")
	p, _ := planOf(t, regenStage{repo: repo, sha: third, previous: entry, prevDir: prevModel})
	assert.Equal(t, regen.ReasonGlobal, p.Reason, "a dependency change regenerates everything (CA-REG-02.3)")
}

// T-REG-02.2 (U, stage): the model stage of a partial regeneration keeps the screens of the previous model that
// were not explored again, with their evidence resolved.
func TestREG02_2_ModelStageMergesThePreviousModel(t *testing.T) {
	ws := modelWorkspace(t)
	require.NoError(t, runStage(t, ws, modelStage{static: true}))
	before := savedModel(t, ws)
	require.NotEmpty(t, before.Screens)

	prev := ws.ArtifactPath(regen.PreviousArtifact())
	require.NoError(t, copyTree(ws.StageDir(modelStageName), prev))
	require.NoError(t, regen.WritePlan(ws.ArtifactPath(regen.PlanArtifact()),
		regen.Plan{FormatVersion: regen.PlanFormatVersion, Previous: "old"}))
	// The new exploration and analysis find nothing: everything comes from the previous model.
	writeJSONFile(t, ws.ArtifactPath(analysis.FactsArtifact()), map[string]any{"formatVersion": 1,
		"facts": []analysis.Fact{}})
	require.NoError(t, os.RemoveAll(ws.StageDir(modelStageName)))
	require.NoError(t, runStage(t, ws, modelStage{static: true, regen: true}))
	after := savedModel(t, ws)
	assert.Equal(t, before.Screens, after.Screens)
	assert.Equal(t, routeFacts(before, model.OriginStatic), routeFacts(after, model.OriginStatic))
}
