package execution

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/camtidev/internal/execution/recipe"
	"github.com/camtordev/camtidev/internal/ingest"
	"github.com/camtordev/camtidev/internal/pipeline"
)

type startOnlyRunner struct {
	started []*Plan
	err     error
}

func (r *startOnlyRunner) Prepare(context.Context, Project) (*Plan, error) { return nil, nil }

func (r *startOnlyRunner) Start(_ context.Context, plan *Plan) (*System, error) {
	r.started = append(r.started, plan)
	return &System{URL: "http://127.0.0.1:1"}, r.err
}

func (r *startOnlyRunner) Stop(context.Context, *System) error { return nil }

// TestORQ03_ReviveStartsSavedRecipe covers the resume defect of docs/plan-de-implementacion.md B.2: a reused
// execution stage starts its system again from the recipe it saved, without questions or the LLM.
func TestORQ03_ReviveStartsSavedRecipe(t *testing.T) {
	dir := t.TempDir()
	rc := recipe.Recipe{Version: recipe.FormatVersion, Method: recipe.MethodRailpack}
	require.NoError(t, recipe.Save(filepath.Join(dir, recipe.FileName), rc))
	runner := &startOnlyRunner{}
	stage := NewStage(runner, StageOptions{})
	ws, err := pipeline.NewWorkspace(t.TempDir())
	require.NoError(t, err)
	env := pipeline.StageEnv{Dir: dir, Logger: slog.New(slog.DiscardHandler), Workspace: ws}
	require.NoError(t, os.MkdirAll(env.InputPath(ingest.SourceArtifact()), 0o750))

	require.NoError(t, stage.Revive(context.Background(), env))

	require.Len(t, runner.started, 1)
	assert.Equal(t, recipe.MethodRailpack, runner.started[0].Recipe.Method)
	assert.Equal(t, dir, runner.started[0].project.WorkDir)
	assert.NoError(t, stage.Stop(context.Background()), "the revived system can be stopped")
}

// TestORQ03_ReviveFailsWithoutSavedRecipe checks that a missing recipe is an error, so the orchestrator
// runs the stage again.
func TestORQ03_ReviveFailsWithoutSavedRecipe(t *testing.T) {
	stage := NewStage(&startOnlyRunner{}, StageOptions{})
	ws, err := pipeline.NewWorkspace(t.TempDir())
	require.NoError(t, err)
	env := pipeline.StageEnv{Dir: t.TempDir(), Logger: slog.New(slog.DiscardHandler), Workspace: ws}

	assert.Error(t, stage.Revive(context.Background(), env))
}
