package explore_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/analysis"
	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/explore/exploretest"
	"github.com/camtordev/bunji/internal/model"
	"github.com/camtordev/bunji/internal/pipeline"
)

// TestEXP05_2_StageReadsDeclaredRoutes: the GET routes of the analysis are declared routes; /oculta, which no
// link reaches, ends up unreachable. A route with a parameter or another method is not visited.
func TestEXP05_2_StageReadsDeclaredRoutes(t *testing.T) {
	env := stageEnv(t)
	facts := []analysis.Fact{
		{Subject: "route:GET /oculta", Predicate: "route", Value: "HiddenController", Origin: model.OriginStatic},
		{Subject: "route:GET /clientes/{cliente}", Predicate: "route", Value: "C@show", Origin: model.OriginStatic},
		{Subject: "route:POST /clientes", Predicate: "route", Value: "C@store", Origin: model.OriginStatic},
	}
	writeArtifact(t, env.Workspace.ArtifactPath(analysis.FactsArtifact()),
		map[string]any{"formatVersion": 1, "facts": facts})
	site := exploretest.DemoSite()
	st := explore.NewStage(explore.StageOptions{Launcher: &exploretest.Launcher{Site: site},
		Exclude: []string{"/lenta"}, RouteFacts: []pipeline.ArtifactRef{analysis.FactsArtifact()}})
	assert.Contains(t, st.Inputs(), analysis.FactsArtifact())
	require.NoError(t, st.Run(context.Background(), env))
	raw, err := os.ReadFile(filepath.Join(env.Dir, explore.ReportFile))
	require.NoError(t, err)
	var rep explore.Report
	require.NoError(t, json.Unmarshal(raw, &rep))
	hidden := route(t, rep, "/oculta")
	assert.Equal(t, explore.StatusUnreachable, hidden.Status)
	assert.True(t, hidden.Declared)
	assert.Zero(t, site.Visits("/clientes/{id}"))
}

func TestDeclaredPaths(t *testing.T) {
	facts := []analysis.Fact{
		{Subject: "route:GET /b", Predicate: "route"}, {Subject: "route:GET b", Predicate: "route"},
		{Subject: "route:GET /a", Predicate: "route.name"}, {Subject: "route:GET /a", Predicate: "route"},
		{Subject: "route:GET /x/{id}", Predicate: "route"}, {Subject: "field:x.y", Predicate: "route"},
	}
	assert.Equal(t, []string{"/a", "/b"}, analysis.DeclaredPaths(facts))
}
