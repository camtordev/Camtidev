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

// With --html the brain stage also writes the page of the brain, in the language of config.yml; without it the page
// is neither declared nor written, so asking for it later runs the stage again.
func TestBrainStageWritesThePageWhenAsked(t *testing.T) {
	ws := reviewWorkspace(t)
	writeJSONFile(t, ws.ArtifactPath(ingest.IdentityArtifact()), ingest.Identity{FormatVersion: 1, Key: "k",
		RepoID: "file:///srv/shop", SHA: "deadbeef"})
	require.NoError(t, runStage(t, ws, reviewStage{decisions: review.Path(t.TempDir()), lang: "es"}))

	require.NoError(t, runStage(t, ws, brainStage{html: true, lang: "es"}))

	page, err := os.ReadFile(filepath.Join(ws.StageDir(brainStageName), brain.HTMLFileName))
	require.NoError(t, err)
	assert.Contains(t, string(page), "<title>Cerebro de shop</title>")
	assert.Contains(t, string(page), `"route":"/customers"`)
	assert.Len(t, brainStage{}.Outputs(), 1)
	assert.Len(t, brainStage{html: true}.Outputs(), 2)
}

// The brain knows the routes that only the code declares, marked as not explored; a screen that the dev hid, or that
// failed, stays out whatever its method. An API has no pages, so all its endpoints are in.
func TestBrainKnowsTheRoutesOfTheCode(t *testing.T) {
	code := func(id, method, route string) model.Screen {
		return model.Screen{ID: id, Method: method, Route: route, Visibility: model.VisibilityHidden,
			Facts: []string{"fct_" + id}}
	}
	full := &model.Model{Screens: []model.Screen{code("reset", "GET", "/reset/{id}"), code("secret", "GET", "/secret"),
		code("send", "POST", "/send"), code("drop", "POST", "/drop"), code("save", "POST", "/secret"),
		code("danger", "GET", "/admin/danger"),
		{ID: "checkout", Method: "GET", Route: "/checkout", Visibility: model.VisibilityVisible}},
		Facts: []model.Fact{{ID: "fct_reset", Evidence: []string{"evd_1"}},
			{ID: "fct_secret", Evidence: []string{"evd_2"}}},
		Fields:   []model.Field{{ID: "fld_new", Screen: "reset", Name: "password"}, {ID: "fld_pay", Screen: "secret"}},
		Rules:    []model.Rule{{ID: "rul_new", Field: "fld_new"}, {ID: "rul_pay", Field: "fld_pay"}},
		Evidence: []model.Evidence{{ID: "evd_1"}, {ID: "evd_2"}}}
	withheld := review.Report{Withheld: []string{"secret", "drop"}, Failed: []string{"checkout"}}
	routes := func(m *model.Model) []string {
		var out []string
		for _, s := range m.Screens {
			out = append(out, s.Method+" "+s.Route)
		}
		return out
	}

	web := withCodeRoutes(&model.Model{Elements: []model.Element{{ID: "elm"}}}, full, withheld, []string{"/admin/*"})
	api := withCodeRoutes(&model.Model{}, full, withheld, []string{"/admin/*"})

	assert.Equal(t, []string{"GET /reset/{id}", "GET /checkout"}, routes(web))
	assert.Equal(t, []model.Fact{full.Facts[0]}, web.Facts)
	assert.Equal(t, []model.Field{full.Fields[0]}, web.Fields)
	assert.Equal(t, []model.Rule{full.Rules[0]}, web.Rules)
	assert.Equal(t, []model.Evidence{{ID: "evd_1"}}, web.Evidence)
	assert.Equal(t, []string{"GET /reset/{id}", "POST /send", "GET /checkout"}, routes(api))
}
