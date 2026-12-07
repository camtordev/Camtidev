package pipeline_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/camtidev/internal/pipeline"
	"github.com/camtordev/camtidev/internal/pipeline/pipelinetest"
)

// liveStage is a fake stage whose effect (a running system) does not survive the process.
type liveStage struct {
	*pipelinetest.Stage
	revived   int
	reviveErr error
}

func (l *liveStage) Revive(context.Context, pipeline.StageEnv) error {
	l.revived++
	return l.reviveErr
}

// TestOrchestrator_ReviveSkippedLiveStage_ExtraORQ03 covers the resume defect of docs/plan-de-implementacion.md
// B.2: a reused stage that implements Reviver is revived before the next stage that really runs, so the
// exploration finds the system up. Extra test: T-ORQ-03.1 and T-ORQ-03.2 stay deferred (D-04).
func TestOrchestrator_ReviveSkippedLiveStage_ExtraORQ03(t *testing.T) {
	h := newHarness(t)
	c := newChain()
	var sawDirty bool
	failOnce(c.explore, &sawDirty)
	live := &liveStage{Stage: c.execution}
	stages := []pipeline.Stage{c.ingest, c.analysis, live, c.explore}

	_, err := h.orchestrator(t, stages...).Run(context.Background())
	require.ErrorIs(t, err, pipeline.ErrStageFailed)
	assert.Zero(t, live.revived, "nothing was reused in the first run")

	_, err = h.orchestrator(t, stages...).Run(context.Background())
	require.NoError(t, err)

	assert.Equal(t, 1, live.revived, "execution is revived once, before explore runs again")
	assert.Equal(t, 1, c.execution.Calls(), "execution itself does not run again")
}

// TestOrchestrator_ReviveNotCalledWhenNothingRuns_ExtraORQ03 checks that a fully reused pipeline does not
// start a system nobody needs.
func TestOrchestrator_ReviveNotCalledWhenNothingRuns_ExtraORQ03(t *testing.T) {
	h := newHarness(t)
	c := newChain()
	live := &liveStage{Stage: c.execution}
	stages := []pipeline.Stage{c.ingest, c.analysis, live, c.explore}

	_, err := h.orchestrator(t, stages...).Run(context.Background())
	require.NoError(t, err)
	_, err = h.orchestrator(t, stages...).Run(context.Background())
	require.NoError(t, err)

	assert.Zero(t, live.revived)
}

// TestOrchestrator_ReviveFailureReruns_ExtraORQ03 checks that a stage that cannot be revived runs again.
func TestOrchestrator_ReviveFailureReruns_ExtraORQ03(t *testing.T) {
	h := newHarness(t)
	c := newChain()
	var sawDirty bool
	failOnce(c.explore, &sawDirty)
	live := &liveStage{Stage: c.execution, reviveErr: errors.New("images gone")}
	stages := []pipeline.Stage{c.ingest, c.analysis, live, c.explore}

	_, err := h.orchestrator(t, stages...).Run(context.Background())
	require.ErrorIs(t, err, pipeline.ErrStageFailed)
	_, err = h.orchestrator(t, stages...).Run(context.Background())
	require.NoError(t, err)

	assert.Equal(t, 1, live.revived)
	assert.Equal(t, 2, c.execution.Calls(), "a failed revive reruns the stage")
}
