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

// T-REG-04.2 (U): the review stage of a regeneration writes review/changes.json and lists every change as a
// pending item, undecided until the dev accepts it.
func TestREG04_2_ChangesArePending(t *testing.T) {
	ws, m := regeneratedWorkspace(t)
	create := modeltest.ScreenID(t, m, "/customers/create")
	// The previous analysis had no phone field: the new model adds it with a required rule.
	store, err := model.NewStore()
	require.NoError(t, err)
	prevDir := ws.ArtifactPath(regen.PreviousArtifact())
	require.NoError(t, store.Save(context.Background(), prevDir, m))
	next := *m
	field := model.FieldID(create, "phone")
	rule := model.RuleID(field, model.RuleRequired, nil)
	next.Fields = append(next.Fields, model.Field{ID: field, Screen: create, Name: "phone", Required: true,
		Rules: []string{rule}})
	next.Rules = append(next.Rules, model.Rule{ID: rule, Field: field, Kind: model.RuleRequired})
	dir := ws.StageDir(modelStageName)
	require.NoError(t, os.RemoveAll(filepath.Join(dir, model.ManifestFileName)))
	require.NoError(t, store.Save(context.Background(), dir, &next))
	require.NoError(t, regen.WritePlan(ws.ArtifactPath(regen.PlanArtifact()),
		regen.Plan{FormatVersion: regen.PlanFormatVersion, Previous: "old"}))
	d := review.New()
	d.Accepted = []string{review.KindModelChange + ":" + rule}
	decisions := review.Path(t.TempDir())
	require.NoError(t, review.Save(decisions, d))

	require.NoError(t, runStage(t, ws, reviewStage{decisions: decisions, lang: "es", regen: true}))
	changes := readChanges(ws.Root())
	require.NotNil(t, changes)
	assert.Equal(t, "old", changes.Previous)
	require.Len(t, changes.Items, 2)
	pending := map[string]bool{}
	for _, it := range readPending(t, ws) {
		if it.Kind == review.KindModelChange {
			pending[it.Subject] = it.Decided
		}
	}
	assert.Equal(t, map[string]bool{field: false, rule: true}, pending)
}

// Without a previous analysis the report is empty and adds no pending item.
func TestREG04_2_FirstAnalysisHasNoChanges(t *testing.T) {
	ws := reviewWorkspace(t)
	require.NoError(t, os.MkdirAll(ws.ArtifactPath(regen.PreviousArtifact()), 0o750))
	decisions := review.Path(t.TempDir())
	require.NoError(t, review.Save(decisions, review.New()))
	require.NoError(t, runStage(t, ws, reviewStage{decisions: decisions, lang: "es", regen: true}))
	changes := readChanges(ws.Root())
	require.NotNil(t, changes)
	assert.Empty(t, changes.Previous)
	assert.Empty(t, changes.Items)
	for _, it := range readPending(t, ws) {
		assert.NotEqual(t, review.KindModelChange, it.Kind)
	}
}

// CA-REG-04.2: bunji review lists the changes of the last run with the other pending items.
func TestREG04_2_ReviewCommandListsTheChanges(t *testing.T) {
	cache := t.TempDir()
	key := "0123456789abcdef0123456789abcdef"
	ws, err := pipeline.DefaultWorkspace(func() (string, error) { return cache, nil }, key)
	require.NoError(t, err)
	require.NoError(t, copyTree(reviewWorkspace(t).Root(), ws.Root()))
	writeJSONFile(t, ws.StatusPath(), pipeline.RunStatus{FormatVersion: pipeline.StatusFormatVersion, RunID: "r1",
		AnalysisKey: key, Stages: []pipeline.StageStatus{}})
	require.NoError(t, os.MkdirAll(ws.StageDir(reviewStageName), 0o750))
	require.NoError(t, regen.WriteChanges(filepath.Join(ws.StageDir(reviewStageName), regen.ChangesFileName),
		regen.Changes{FormatVersion: 1, Previous: "old", Items: []regen.ModelChange{{Kind: model.ChangeAdded,
			Collection: regen.CollectionFields, ID: "fld_1", Label: "phone"}}}))

	in, err := WorkspaceReview{CacheDir: func() (string, error) { return cache, nil }}.Review(t.Context())
	require.NoError(t, err)
	var found bool
	for _, it := range in.Extra {
		if it.ID == review.KindModelChange+":fld_1" {
			found = true
			assert.Equal(t, "added fields: phone", it.Detail)
		}
	}
	assert.True(t, found)
}
