package cli

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/brain"
	"github.com/camtordev/bunji/internal/ingest"
	"github.com/camtordev/bunji/internal/model"
	"github.com/camtordev/bunji/internal/model/modeltest"
	"github.com/camtordev/bunji/internal/review"
)

// The brain stage packs the published model, not the raw one: a screen the dev hid is not in the brain, and
// the brain names the commit and the exploration of the run.
func TestBrainStagePacksThePublishedModel(t *testing.T) {
	ws := reviewWorkspace(t)
	writeJSONFile(t, ws.ArtifactPath(ingest.IdentityArtifact()), ingest.Identity{FormatVersion: 1, Key: "k",
		RepoID: "https://user:secret@example.com/acme/shop.git", SHA: "deadbeef", ToolVersion: "test"})
	m := modeltest.FLAR(t)
	d := review.New()
	require.NoError(t, d.SetVisibility(modeltest.ScreenID(t, m, "/users"), model.VisibilityHidden))
	decisions := review.Path(t.TempDir())
	require.NoError(t, review.Save(decisions, d))
	require.NoError(t, runStage(t, ws, reviewStage{decisions: decisions, lang: "es"}))

	require.NoError(t, runStage(t, ws, brainStage{}))

	data, err := os.ReadFile(filepath.Join(ws.StageDir(brainStageName), brain.FileName))
	require.NoError(t, err)
	f, err := brain.Decode(data)
	require.NoError(t, err)
	project := f.Meta["project"].(map[string]any)
	assert.Equal(t, "deadbeef", project["commit"])
	assert.Equal(t, "shop", project["name"], "the name carries neither the URL nor its credentials")
	assert.NotContains(t, string(data), "secret")
	ids := map[string]bool{}
	for _, n := range f.Nodes {
		ids[n.ID] = true
	}
	assert.True(t, ids["screen:/customers"])
	assert.False(t, ids["screen:/users"], "a hidden screen never reaches the brain")
	assert.True(t, ids["screen:/oculta"], "a route no link reaches is in the brain, marked")
}

func TestBrainProjectName(t *testing.T) {
	for repo, want := range map[string]string{
		"https://github.com/acme/shop.git": "shop", "file:///tmp/runs/f-demo": "f-demo", "/srv/app/": "app", "": "",
	} {
		assert.Equal(t, want, projectName(repo), repo)
	}
}
