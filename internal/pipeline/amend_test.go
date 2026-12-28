package pipeline_test

import (
	"context"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/pipeline"
)

// amendingStage writes in the recipe of the execution, as the ready stage does with the answers of the dev.
type amendingStage struct{ pipeline.Stage }

func (a amendingStage) Amends() []pipeline.ArtifactRef { return []pipeline.ArtifactRef{refRecipe} }

func (a amendingStage) Run(ctx context.Context, env pipeline.StageEnv) error {
	if err := os.WriteFile(env.InputPath(refRecipe), []byte("with the answer of the dev"), 0o600); err != nil {
		return err
	}
	return a.Stage.Run(ctx, env)
}

// A stage that keeps something in the recipe does not stop the ones after it, and a later run settles and reuses it.
func TestOrchestrator_AStageAmendsAnEarlierOne(t *testing.T) {
	h := newHarness(t)
	c := newChain()
	asks := amendingStage{stageOf("ready", refRecipe, pipeline.ArtifactRef{Stage: "ready", Name: "users.json",
		FormatVersion: 1})}
	stages := []pipeline.Stage{c.ingest, c.analysis, c.execution, asks, c.explore}

	_, err := h.orchestrator(t, stages...).Run(context.Background())
	require.NoError(t, err, "explore reads the recipe with the answer")

	executed, explored := c.execution.Calls(), c.explore.Calls()
	_, err = h.orchestrator(t, stages...).Run(context.Background())
	require.NoError(t, err)
	assert.Equal(t, executed, c.execution.Calls(), "the system is not built again for an answer")
	assert.Equal(t, explored, c.explore.Calls())
}
