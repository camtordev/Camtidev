package analysis_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/analysis"
	"github.com/camtordev/bunji/internal/analysis/stack"
	"github.com/camtordev/bunji/internal/ingest"
	"github.com/camtordev/bunji/internal/ingest/ingesttest"
	"github.com/camtordev/bunji/internal/pipeline"
)

// stageFacts runs the analysis of a project with some extractors and returns the values of facts.json by "<subject>
// <predicate>".
func stageFacts(t *testing.T, files map[string]string, extractors ...analysis.Extractor) map[string][]string {
	t.Helper()
	repo := ingesttest.NewRepo(t)
	for name, content := range files {
		repo.Write(name, content)
	}
	repo.Commit("app")
	ing, err := ingest.New(ingest.Options{ToolVersion: "test-1"})
	require.NoError(t, err)
	source := ingest.Source{Path: repo.Dir, Ref: "HEAD"}
	id, err := ing.Identify(context.Background(), source)
	require.NoError(t, err)
	ws, err := pipeline.NewWorkspace(filepath.Join(t.TempDir(), id.Key))
	require.NoError(t, err)
	detector, err := stack.NewEmbedded()
	require.NoError(t, err)
	orch, err := pipeline.New(pipeline.Config{Workspace: ws,
		Stages: []pipeline.Stage{ingest.NewStage(ing, source, id), analysis.NewStage(detector, extractors...)}})
	require.NoError(t, err)
	_, err = orch.Run(context.Background())
	require.NoError(t, err)
	path := filepath.Join(ws.Root(), analysis.StageName, analysis.FactsFileName)
	require.FileExists(t, path)
	facts, err := analysis.ReadFacts(path)
	require.NoError(t, err)
	got := map[string][]string{}
	for _, f := range facts {
		got[f.Subject+" "+f.Predicate] = append(got[f.Subject+" "+f.Predicate], f.Value)
	}
	return got
}

// HU-ANA-02, CA-ANA-02.2: the guards of a Gin application are facts of its analysis, beside the routes.
func TestANA02_2_GinGuardsAreFacts(t *testing.T) {
	got := stageFacts(t, map[string]string{
		"go.mod": "module example.com/app\n\ngo 1.22\n\nrequire github.com/gin-gonic/gin v1.10.0\n",
		"main.go": "package main\n\nimport \"github.com/gin-gonic/gin\"\n\n" +
			"func auth(c *gin.Context) { c.AbortWithStatus(401) }\n\n" +
			"func main() {\n\tr := gin.Default()\n\tr.GET(\"/open\", nil)\n\tr.GET(\"/me\", auth, nil)\n}\n",
	})
	assert.Equal(t, map[string][]string{"route:GET /me route.middleware": {"main.auth"}}, got)
}
