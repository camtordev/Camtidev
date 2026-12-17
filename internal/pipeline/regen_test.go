package pipeline_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/pipeline"
	"github.com/camtordev/bunji/internal/pipeline/pipelinetest"
)

// standaloneRefresh is a stage that runs on every run and reads only saved artifacts, like the review stage.
type standaloneRefresh struct{ *pipelinetest.Stage }

func (standaloneRefresh) Refresh() bool    { return true }
func (standaloneRefresh) Standalone() bool { return true }

// TestREG01_1_RegenerateWithoutChangesStartsNothing: with the same analysis key every stage is reused and the
// stage that always runs does not start the system again (CA-REG-01.1).
func TestREG01_1_RegenerateWithoutChangesStartsNothing(t *testing.T) {
	h := newHarness(t)
	c := newChain()
	live := &liveStage{Stage: c.execution}
	review := standaloneRefresh{stageOf("review", refStates, refPublished)}
	stages := []pipeline.Stage{c.ingest, c.analysis, live, c.explore, review}

	_, err := h.orchestrator(t, stages...).Run(context.Background())
	require.NoError(t, err)
	_, err = h.orchestrator(t, stages...).Run(context.Background())
	require.NoError(t, err)

	assert.Zero(t, live.revived, "the system is not started again")
	assert.Equal(t, 1, c.explore.Calls(), "no new exploration")
	assert.Equal(t, 2, review.Calls())
}

// TestREG01_2_ForcedRegenerationIgnoresTheCache: Forget makes every stage run again (CA-REG-01.2).
func TestREG01_2_ForcedRegenerationIgnoresTheCache(t *testing.T) {
	h := newHarness(t)
	c := newChain()
	_, err := h.orchestrator(t, c.stages()...).Run(context.Background())
	require.NoError(t, err)

	require.NoError(t, h.ws.Forget())
	_, err = h.orchestrator(t, c.stages()...).Run(context.Background())
	require.NoError(t, err)

	assert.Equal(t, []int{2, 2, 2, 2}, c.calls())
}

// Forget on a workspace that does not exist yet is not an error.
func TestREG01_ForgetWithoutWorkspace(t *testing.T) {
	ws, err := pipeline.NewWorkspace(t.TempDir() + "/missing")
	require.NoError(t, err)
	require.NoError(t, ws.Forget())
}
