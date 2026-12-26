package pipeline_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/pipeline"
)

// D-25: a stage that changed what the running system starts from has the earlier stages revived and runs again; the
// stages before keep their work.
func TestOrchestrator_RebuildRevivesAndRunsAgain_ExtraORQ03(t *testing.T) {
	h := newHarness(t)
	c := newChain()
	live := &liveStage{Stage: c.execution}
	c.explore.RunFunc = func(ctx context.Context, env pipeline.StageEnv) error {
		if c.explore.Calls() == 1 {
			return pipeline.ErrRebuild
		}
		return c.explore.WriteOutputs(ctx, env)
	}

	_, err := h.orchestrator(t, c.ingest, c.analysis, live, c.explore).Run(context.Background())

	require.NoError(t, err)
	assert.Equal(t, 1, live.revived)
	assert.Equal(t, 1, c.execution.Calls())
	assert.Equal(t, 1, c.ingest.Calls())
	assert.Equal(t, 2, c.explore.Calls())
}

// A stage that never has enough fails instead of building forever.
func TestOrchestrator_RebuildsAreBounded_ExtraORQ03(t *testing.T) {
	h := newHarness(t)
	c := newChain()
	live := &liveStage{Stage: c.execution}
	c.explore.RunFunc = func(context.Context, pipeline.StageEnv) error { return pipeline.ErrRebuild }

	_, err := h.orchestrator(t, c.ingest, c.analysis, live, c.explore).Run(context.Background())

	require.ErrorIs(t, err, pipeline.ErrStageFailed)
	assert.Equal(t, 5, live.revived)
}
