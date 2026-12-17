package cli

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/execution"
	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/model"
	"github.com/camtordev/bunji/internal/model/modeltest"
	"github.com/camtordev/bunji/internal/pipeline"
	"github.com/camtordev/bunji/internal/review"
)

// reviewWorkspace writes the F-LAR model as the output of the model stage, an exploration with one
// unreachable route and an execution with one replaced API origin.
func reviewWorkspace(t *testing.T) pipeline.Workspace {
	t.Helper()
	ws, err := pipeline.NewWorkspace(filepath.Join(t.TempDir(), "k"))
	require.NoError(t, err)
	res := modeltest.FLARResources(t)
	dir := ws.StageDir(modelStageName)
	store, err := model.NewStore()
	require.NoError(t, err)
	require.NoError(t, os.MkdirAll(dir, 0o750))
	require.NoError(t, store.Save(context.Background(), dir, modeltest.FLAR(t)))
	require.NoError(t, copyTree(res.EvidenceDir, filepath.Join(dir, model.EvidenceDirName)))
	require.NoError(t, model.WriteEvidenceIndex(context.Background(), dir, res.Index))
	writeJSONFile(t, ws.ArtifactPath(explore.ReportArtifact()), explore.Report{Routes: []explore.RouteReport{
		{Route: "/oculta", Sample: "/oculta", Declared: true, Status: explore.StatusUnreachable},
		{Route: "/customers", Sample: "/customers", Linked: true, Status: explore.StatusFunctional}}})
	writeJSONFile(t, ws.ArtifactPath(execution.PendingArtifact()), []execution.PendingItem{
		{Type: "hardcoded_api_url", Component: "web", Detail: "http://localhost:8000"}})
	return ws
}

func readPending(t *testing.T, ws pipeline.Workspace) []review.Item {
	t.Helper()
	var p pendingFile
	require.NoError(t, readJSONFile(filepath.Join(ws.StageDir(reviewStageName), pendingFileName), &p))
	return p.Items
}

// The review stage publishes the model with the decisions of review.yml, blocks the hidden routes, copies
// only the evidence left and lists the pending items of every stage (HU-REV-01, 03 and 05).
func TestREV_ReviewStagePublishes(t *testing.T) {
	ws := reviewWorkspace(t)
	m := modeltest.FLAR(t)
	users := modeltest.ScreenID(t, m, "/users")
	d := review.New()
	require.NoError(t, d.SetVisibility(users, model.VisibilityHidden))
	decisions := review.Path(t.TempDir())
	require.NoError(t, review.Save(decisions, d))

	require.NoError(t, runStage(t, ws, reviewStage{decisions: decisions, lang: "es"}))
	pubDir := ws.ArtifactPath(publishedArtifact())
	store, err := model.NewStore()
	require.NoError(t, err)
	pub, err := store.Load(context.Background(), pubDir)
	require.NoError(t, err)
	for _, s := range pub.Screens {
		assert.NotEqual(t, users, s.ID)
	}
	blocked, err := model.ReadBlocked(context.Background(), pubDir)
	require.NoError(t, err)
	assert.Equal(t, []model.BlockedRoute{{Route: "/users", Method: "GET", Title: "Usuarios"}}, blocked,
		"the title lets the agent recognise questions about the hidden screen (CA-AGE-05.1)")
	idx, err := model.ReadEvidenceIndex(context.Background(), pubDir)
	require.NoError(t, err)
	require.NoError(t, model.VerifyEvidence(context.Background(), pub, model.Resources{
		SourceDir: modeltest.FLARResources(t).SourceDir, EvidenceDir: filepath.Join(pubDir, model.EvidenceDirName),
		Index: idx}))
	for _, s := range m.States {
		if s.Screen == users {
			assert.NoFileExists(t, filepath.Join(pubDir, model.EvidenceDirName, "screenshots", s.ID+".png"))
		}
	}

	kinds := map[string]bool{}
	for _, it := range readPending(t, ws) {
		kinds[it.Kind] = true
	}
	assert.True(t, kinds[review.KindScreenUnreachable])
	assert.True(t, kinds["hardcoded_api_url"])
	assert.True(t, kinds[review.KindDiscrepancy])
}

// Without review.yml the stage publishes the model as generated.
func TestREV_ReviewStageWithoutDecisions(t *testing.T) {
	ws := reviewWorkspace(t)
	require.NoError(t, runStage(t, ws, reviewStage{decisions: filepath.Join(t.TempDir(), "none.yml"), lang: "es"}))
	store, err := model.NewStore()
	require.NoError(t, err)
	pub, err := store.Load(context.Background(), ws.ArtifactPath(publishedArtifact()))
	require.NoError(t, err)
	assert.Len(t, pub.Screens, len(modeltest.FLAR(t).Screens))
	assert.True(t, reviewStage{}.Refresh())
}

// WorkspaceReview reads the model and the pending items of the workspace of the last run.
func TestREV_WorkspaceReviewReadsTheLastRun(t *testing.T) {
	cache := t.TempDir()
	key := "0123456789abcdef0123456789abcdef"
	ws, err := pipeline.DefaultWorkspace(func() (string, error) { return cache, nil }, key)
	require.NoError(t, err)
	src := reviewWorkspace(t)
	require.NoError(t, copyTree(src.Root(), ws.Root()))
	writeJSONFile(t, ws.StatusPath(), pipeline.RunStatus{FormatVersion: pipeline.StatusFormatVersion, RunID: "r1",
		AnalysisKey: key, Stages: []pipeline.StageStatus{}})

	in, err := WorkspaceReview{CacheDir: func() (string, error) { return cache, nil }}.Review(t.Context())
	require.NoError(t, err)
	assert.Equal(t, len(modeltest.FLAR(t).Screens), len(in.Model.Screens))
	kinds := map[string]bool{}
	for _, it := range in.Extra {
		kinds[it.Kind] = true
	}
	assert.True(t, kinds[review.KindScreenUnreachable])
	assert.True(t, kinds["hardcoded_api_url"])

	_, err = WorkspaceReview{CacheDir: func() (string, error) { return t.TempDir(), nil }}.Review(t.Context())
	assert.ErrorIs(t, err, ErrNoData)
}
