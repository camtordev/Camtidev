package cli

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/model"
	"github.com/camtordev/bunji/internal/model/modeltest"
	"github.com/camtordev/bunji/internal/pipeline"
	"github.com/camtordev/bunji/internal/regen"
	"github.com/camtordev/bunji/internal/review"
)

// goneScreen is the ID a screen removed from the code had: the regenerated model no longer has it.
const goneScreen = "scr_0123456789ab"

// regeneratedWorkspace is the workspace of a regeneration after a change to the customer form: its model is
// the previous model merged with the screens explored again.
func regeneratedWorkspace(t *testing.T) (pipeline.Workspace, *model.Model) {
	t.Helper()
	ws := reviewWorkspace(t)
	prev := modeltest.FLAR(t)
	p := regen.Affect([]string{createView}, prev)
	require.False(t, p.Full)
	merged, _ := regen.Merge(prev, modeltest.FLAR(t), p.Affected)
	require.NoError(t, model.CheckIntegrity(merged))
	store, err := model.NewStore()
	require.NoError(t, err)
	dir := ws.StageDir(modelStageName)
	require.NoError(t, os.RemoveAll(filepath.Join(dir, model.ManifestFileName)))
	require.NoError(t, store.Save(context.Background(), dir, merged))
	return ws, merged
}

// T-REG-03.1 (U): the decisions of review.yml are applied again on the regenerated model: the hidden screen
// stays hidden although another screen changed.
func TestREG03_1_DecisionsSurviveTheRegeneration(t *testing.T) {
	ws, m := regeneratedWorkspace(t)
	users := modeltest.ScreenID(t, m, "/users")
	d := review.New()
	require.NoError(t, d.SetVisibility(users, model.VisibilityHidden))
	decisions := review.Path(t.TempDir())
	require.NoError(t, review.Save(decisions, d))

	require.NoError(t, runStage(t, ws, reviewStage{decisions: decisions, lang: "es"}))
	store, err := model.NewStore()
	require.NoError(t, err)
	pub, err := store.Load(context.Background(), ws.ArtifactPath(publishedArtifact()))
	require.NoError(t, err)
	for _, s := range pub.Screens {
		assert.NotEqual(t, users, s.ID, "the screen stays hidden")
	}
	assert.NotEmpty(t, pub.Screens)
}

// T-REG-03.2 (U): a decision on a screen that the regeneration no longer finds is reported as orphan and is
// a pending item.
func TestREG03_2_DecisionOnARemovedScreenIsOrphan(t *testing.T) {
	ws, _ := regeneratedWorkspace(t)
	d := review.New()
	require.NoError(t, d.SetVisibility(goneScreen, model.VisibilityHidden))
	decisions := review.Path(t.TempDir())
	require.NoError(t, review.Save(decisions, d))

	require.NoError(t, runStage(t, ws, reviewStage{decisions: decisions, lang: "es"}))
	var rep review.Report
	require.NoError(t, readJSONFile(filepath.Join(ws.StageDir(reviewStageName), reviewReportName), &rep))
	assert.Equal(t, []string{goneScreen}, rep.Orphans)
	var found bool
	for _, it := range readPending(t, ws) {
		if it.Kind == review.KindOrphan && it.Subject == goneScreen {
			found = true
			assert.False(t, it.Decided, "the dev has to look at it")
		}
	}
	assert.True(t, found, "the orphan decision is pending")
}
