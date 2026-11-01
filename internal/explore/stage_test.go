package explore_test

import (
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/camtidev/internal/execution"
	"github.com/camtordev/camtidev/internal/execution/recipe"
	"github.com/camtordev/camtidev/internal/explore"
	"github.com/camtordev/camtidev/internal/explore/exploretest"
	"github.com/camtordev/camtidev/internal/model"
	"github.com/camtordev/camtidev/internal/pipeline"
	"github.com/camtordev/camtidev/internal/seed"
)

// stageEnv writes the artifacts the explore stage reads: a running system, its recipe and the
// test users of the seed stage.
func stageEnv(t *testing.T) pipeline.StageEnv {
	t.Helper()
	ws, err := pipeline.NewWorkspace(filepath.Join(t.TempDir(), "demo"))
	require.NoError(t, err)
	sys := execution.System{Project: "camtidev-demo", URL: "http://127.0.0.1:49153", Web: "app"}
	writeArtifact(t, ws.ArtifactPath(execution.SystemArtifact()), sys)
	rc := recipe.Recipe{Version: recipe.FormatVersion, Method: recipe.MethodRailpack,
		Components: []recipe.Component{{Name: "app", Path: ".", Port: 3000}}}
	require.NoError(t, recipe.Save(ws.ArtifactPath(execution.RecipeArtifact()), rc))
	users := []seed.UserRecord{
		{Role: "admin", Login: exploretest.AdminLogin, Password: exploretest.AdminPassword},
		{Role: "admin", Login: "otro@f-demo.test", Password: "x"},
		{Role: "staff", Login: exploretest.StaffLogin, Password: exploretest.StaffPassword},
	}
	writeArtifact(t, ws.ArtifactPath(pipeline.ArtifactRef{Stage: seed.StageName, Name: seed.UsersFile,
		FormatVersion: 1}), users)
	dir := ws.StageDir(explore.StageName)
	require.NoError(t, os.MkdirAll(dir, 0o750))
	return pipeline.StageEnv{Dir: dir, Logger: slog.New(slog.DiscardHandler), Workspace: ws}
}

func writeArtifact(t *testing.T, path string, v any) {
	t.Helper()
	data, err := json.Marshal(v)
	require.NoError(t, err)
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o750))
	require.NoError(t, os.WriteFile(path, data, 0o600))
}

// TestStageWritesArtifacts: the stage launches the browser on the sandbox network, logs in with
// the first user of each role, writes the model input, the evidence with its index and the report,
// and closes the browser.
func TestStageWritesArtifacts(t *testing.T) {
	env := stageEnv(t)
	site := exploretest.DemoSite()
	launcher := &exploretest.Launcher{Site: site}
	st := explore.NewStage(explore.StageOptions{Launcher: launcher, Exclude: []string{"/lenta"}})
	require.NoError(t, st.Run(context.Background(), env))
	assert.Equal(t, explore.Target{HostURL: "http://127.0.0.1:49153", Network: "camtidev-demo_default",
		InternalURL: "http://app:3000"}, launcher.Target())
	assert.True(t, launcher.Closed())
	assert.Len(t, site.Submissions(), 2, "one login per role")
	assert.Zero(t, site.Visits("/lenta"))
	for _, out := range st.Outputs() {
		if out.Name == explore.EvidenceDir {
			assert.DirExists(t, env.Workspace.ArtifactPath(out))
		} else {
			assert.FileExists(t, env.Workspace.ArtifactPath(out))
		}
	}
	var in model.Input
	data, err := os.ReadFile(filepath.Join(env.Dir, explore.InputFile))
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(data, &in))
	b, err := model.NewBuilder()
	require.NoError(t, err)
	m, err := b.Build(context.Background(), in)
	require.NoError(t, err)
	assert.Equal(t, env.Workspace.AnalysisKey(), m.AnalysisKey)
	idx, err := model.ReadEvidenceIndex(context.Background(), env.Dir)
	require.NoError(t, err)
	require.NoError(t, model.VerifyEvidence(context.Background(), m, model.Resources{
		EvidenceDir: filepath.Join(env.Dir, explore.EvidenceDir), Index: idx}))
	assert.Len(t, idx.Screenshots, len(m.States))
	raw, err := os.ReadFile(filepath.Join(env.Dir, explore.ReportFile))
	require.NoError(t, err)
	assert.NotContains(t, string(raw), exploretest.AdminPassword, "credentials never reach the report")
	assert.NotContains(t, string(data), exploretest.AdminPassword, "credentials never reach the model")
}

// TestStageNeedsLauncher: without a launcher the stage fails before reading anything.
func TestStageNeedsLauncher(t *testing.T) {
	err := explore.NewStage(explore.StageOptions{}).Run(context.Background(), stageEnv(t))
	require.ErrorIs(t, err, explore.ErrInvalidInput)
}
