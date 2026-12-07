package analysis_test

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/analysis"
	"github.com/camtordev/bunji/internal/analysis/stack"
	"github.com/camtordev/bunji/internal/ingest"
	"github.com/camtordev/bunji/internal/ingest/ingesttest"
	"github.com/camtordev/bunji/internal/model"
	"github.com/camtordev/bunji/internal/pipeline"
)

// TestStage_WritesStackJSONAfterIngest runs ingest and analysis in a workspace (HU-ANA-01, step 10): stack.json
// holds the stack of the copy, and the copy is not touched.
func TestStage_WritesStackJSONAfterIngest(t *testing.T) {
	src := filepath.Join("..", "..", "testdata", "fixtures", "f-unk")
	repo := ingesttest.NewRepo(t)
	require.NoError(t, filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, rerr := os.ReadFile(p)
		rel, _ := filepath.Rel(src, p)
		repo.Write(filepath.ToSlash(rel), string(data))
		return rerr
	}))
	repo.Commit("f-unk")
	ing, err := ingest.New(ingest.Options{ToolVersion: "test-1"})
	require.NoError(t, err)
	source := ingest.Source{Path: repo.Dir, Ref: "HEAD"}
	id, err := ing.Identify(context.Background(), source)
	require.NoError(t, err)
	ws, err := pipeline.NewWorkspace(filepath.Join(t.TempDir(), id.Key))
	require.NoError(t, err)
	detector, err := stack.NewEmbedded()
	require.NoError(t, err)
	extractor := fakeExtractor{}
	orch, err := pipeline.New(pipeline.Config{Workspace: ws,
		Stages: []pipeline.Stage{ingest.NewStage(ing, source, id), analysis.NewStage(detector, extractor)}})
	require.NoError(t, err)

	_, err = orch.Run(context.Background())

	require.NoError(t, err)
	rep, err := analysis.ReadStack(filepath.Join(ws.Root(), analysis.StageName, analysis.StackFileName))
	require.NoError(t, err)
	require.Len(t, rep.Components, 1)
	assert.Equal(t, analysis.FrameworkUnknown, rep.Components[0].Framework)
	assert.Equal(t, analysis.StageName, analysis.NewStage(detector).Name())
	facts, err := analysis.ReadFacts(filepath.Join(ws.Root(), analysis.StageName, analysis.FactsFileName))
	require.NoError(t, err)
	require.Len(t, facts, 1)
	assert.Equal(t, "route:GET /", facts[0].Subject)
	assert.FileExists(t, filepath.Join(ws.Root(), analysis.StageName, analysis.UnparsedFileName))
}

type fakeExtractor struct{}

func (fakeExtractor) Extract(context.Context, string, analysis.StackReport) (analysis.Extraction, error) {
	return analysis.Extraction{Facts: []analysis.Fact{{Subject: "route:GET /", Predicate: "route", Value: "x",
		Origin: model.OriginStatic}}}, nil
}
