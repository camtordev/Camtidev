package cli

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/adapters"
	"github.com/camtordev/bunji/internal/analysis"
	"github.com/camtordev/bunji/internal/analysis/adapter"
	"github.com/camtordev/bunji/internal/analysis/introspect"
	"github.com/camtordev/bunji/internal/execution"
	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/ingest"
	"github.com/camtordev/bunji/internal/model"
	"github.com/camtordev/bunji/internal/pipeline"
)

const routeListOutput = `[{"method":"GET|HEAD","uri":"customers","name":"customers.index",` +
	`"action":"App\\Http\\Controllers\\CustomerController@index","middleware":["web","auth"]},` +
	`{"method":"POST","uri":"customers","name":"customers.store",` +
	`"action":"App\\Http\\Controllers\\CustomerController@store","middleware":["web","auth"]}]`

type routeExec struct{ fail bool }

func (e routeExec) Exec(context.Context, string, map[string]string, ...string) (string, error) {
	if e.fail {
		return "", os.ErrPermission
	}
	return routeListOutput, nil
}

func writeJSONFile(t *testing.T, path string, v any) {
	t.Helper()
	data, err := json.Marshal(v)
	require.NoError(t, err)
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o750))
	require.NoError(t, os.WriteFile(path, data, 0o600))
}

// modelWorkspace writes what the model stage reads: the source with its route file, the static facts, an
// empty exploration and the recipe of a Laravel component.
func modelWorkspace(t *testing.T) pipeline.Workspace {
	t.Helper()
	ws, err := pipeline.NewWorkspace(filepath.Join(t.TempDir(), "k"))
	require.NoError(t, err)
	src := ws.ArtifactPath(ingest.SourceArtifact())
	routes := []byte("<?php\nRoute::get('/customers', [CustomerController::class, 'index']);\n")
	require.NoError(t, os.MkdirAll(filepath.Join(src, "routes"), 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(src, "routes", "web.php"), routes, 0o600))
	sum := sha256.Sum256(routes)
	static := analysis.Fact{Subject: "route:GET /customers", Predicate: "route", Value: "CustomerController@index",
		Origin: model.OriginStatic, Evidence: []model.Evidence{{Kind: model.EvidenceCode, Ref: "routes/web.php:2",
			Hash: "sha256:" + hex.EncodeToString(sum[:])}}}
	writeJSONFile(t, ws.ArtifactPath(analysis.FactsArtifact()), map[string]any{"formatVersion": 1,
		"facts": []analysis.Fact{static}})
	writeJSONFile(t, ws.ArtifactPath(explore.InputArtifact()), model.Input{AnalysisKey: "k"})
	require.NoError(t, os.MkdirAll(ws.ArtifactPath(explore.EvidenceArtifact()), 0o750))
	require.NoError(t, model.WriteEvidenceIndex(context.Background(),
		filepath.Dir(ws.ArtifactPath(explore.IndexArtifact())), model.EvidenceIndex{}))
	writeJSONFile(t, ws.ArtifactPath(execution.SystemArtifact()), execution.System{Web: "web"})
	require.NoError(t, recipe.Save(ws.ArtifactPath(execution.RecipeArtifact()), recipe.Recipe{
		Version: recipe.FormatVersion, Method: recipe.MethodRailpack,
		Components: []recipe.Component{{Name: "web", Path: ".", Framework: "laravel", Port: 8000}}}))
	return ws
}

func runStage(t *testing.T, ws pipeline.Workspace, s pipeline.Stage) error {
	t.Helper()
	dir := ws.StageDir(s.Name())
	require.NoError(t, os.MkdirAll(dir, 0o750))
	return s.Run(context.Background(), pipeline.StageEnv{Dir: dir, Logger: slog.New(slog.DiscardHandler),
		Workspace: ws})
}

func savedModel(t *testing.T, ws pipeline.Workspace) *model.Model {
	t.Helper()
	store, err := model.NewStore()
	require.NoError(t, err)
	m, err := store.Load(context.Background(), ws.StageDir(modelStageName))
	require.NoError(t, err)
	return m
}

func routeFacts(m *model.Model, origin model.Origin) int {
	n := 0
	for _, f := range m.Facts {
		if f.Predicate == "route" && f.Origin == origin {
			n++
		}
	}
	return n
}

// T-ANA-02.1 (U): the routes of the introspection reach the saved model, with their evidence resolved.
func TestANA02_1_ModelStageAddsIntrospectedRoutes(t *testing.T) {
	ws := modelWorkspace(t)
	list, problems := adapter.Load(adapters.Files())
	require.Empty(t, problems)
	require.NoError(t, runStage(t, ws, introspect.NewStage(introspect.StageOptions{Adapters: list,
		Exec: routeExec{}})))
	require.NoError(t, runStage(t, ws, modelStage{static: true, introspect: true}))
	m := savedModel(t, ws)
	assert.Equal(t, 2, routeFacts(m, model.OriginIntrospection), "as many routes as route:list lists")
	assert.Equal(t, 1, routeFacts(m, model.OriginStatic))
	assert.Len(t, m.Screens, 2)
	_, err := os.Stat(filepath.Join(ws.StageDir(modelStageName), model.EvidenceDirName, "introspection",
		"web-routes.json"))
	require.NoError(t, err, "the introspection output is in the evidence of the model")
}

// T-ANA-02.3 (U): a failed introspection does not stop the run; the model keeps the static routes.
func TestANA02_3_ModelStageKeepsStaticRoutes(t *testing.T) {
	ws := modelWorkspace(t)
	list, _ := adapter.Load(adapters.Files())
	require.NoError(t, runStage(t, ws, introspect.NewStage(introspect.StageOptions{Adapters: list,
		Exec: routeExec{fail: true}})))
	report, err := os.ReadFile(ws.ArtifactPath(introspect.ReportArtifact()))
	require.NoError(t, err)
	assert.Contains(t, string(report), `"error"`)
	require.NoError(t, runStage(t, ws, modelStage{static: true, introspect: true}))
	m := savedModel(t, ws)
	assert.Zero(t, routeFacts(m, model.OriginIntrospection))
	assert.Equal(t, 1, routeFacts(m, model.OriginStatic))
}
