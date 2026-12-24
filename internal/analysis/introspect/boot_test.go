package introspect_test

import (
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/adapters"
	"github.com/camtordev/bunji/internal/analysis"
	"github.com/camtordev/bunji/internal/analysis/adapter"
	"github.com/camtordev/bunji/internal/analysis/introspect"
	"github.com/camtordev/bunji/internal/execution"
	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/pipeline"
)

// CA-ANA-02.1: the commands that start the application again run in a stage of their own, before the test data, and the
// other stage joins the facts, the report and the evidence of both.
func TestANA02_1_CommandsThatStartTheApplicationRunApart(t *testing.T) {
	list, problems := adapter.Introspections(adapters.Files())
	require.Empty(t, problems)
	ws, err := pipeline.NewWorkspace(t.TempDir())
	require.NoError(t, err)
	rc := recipe.Recipe{Version: 1, Key: strings.Repeat("a", 64), LockHash: strings.Repeat("b", 64),
		Method: recipe.MethodRailpack,
		Components: []recipe.Component{{Name: "api", Path: "api", Framework: "express", Port: 3000},
			{Name: "web", Path: "web", Framework: "django", Port: 8000}},
		Health: recipe.Health{Component: "web", Path: "/", TimeoutSeconds: 1}}
	path := ws.ArtifactPath(execution.RecipeArtifact())
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o750))
	require.NoError(t, recipe.Save(path, rc))
	exec := &fakeExec{out: map[string]string{"api": jsonRoutes, "web": jsonRoutes}}
	run := func(s *introspect.Stage) {
		dir := ws.StageDir(s.Name())
		require.NoError(t, os.MkdirAll(dir, 0o750))
		require.NoError(t, s.Run(context.Background(), pipeline.StageEnv{Dir: dir, Workspace: ws,
			Logger: slog.New(slog.DiscardHandler)}))
	}

	run(introspect.NewBootStage(introspect.StageOptions{Adapters: list, Exec: exec}))
	require.Len(t, exec.calls, 1)
	assert.Contains(t, exec.calls[0], "api:")
	run(introspect.NewStage(introspect.StageOptions{Adapters: list, Exec: exec, AfterBoot: true}))

	require.Len(t, exec.calls, 2, "no command runs twice")
	assert.Contains(t, exec.calls[1], "web:")
	facts, err := analysis.ReadFacts(ws.ArtifactPath(introspect.FactsArtifact()))
	require.NoError(t, err)
	assert.Len(t, facts, 10, "five facts of each component")
	data, err := os.ReadFile(ws.ArtifactPath(introspect.ReportArtifact()))
	require.NoError(t, err)
	var rep struct{ Components []introspect.ComponentReport }
	require.NoError(t, json.Unmarshal(data, &rep))
	require.Len(t, rep.Components, 2)
	for _, c := range rep.Components {
		assert.Equal(t, introspect.OriginIntrospection, c.Origin, c.Component)
		assert.FileExists(t, filepath.Join(ws.ArtifactPath(introspect.EvidenceArtifact()), "introspection",
			c.Component+"-routes.json"))
	}
}
