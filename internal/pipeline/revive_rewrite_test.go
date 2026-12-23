package pipeline_test

import (
	"context"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/pipeline"
)

// rewritingStage is a live stage whose revival rewrites its output, as the execution stage rewrites system.json
// with the new port of the revived system.
type rewritingStage struct {
	*liveStage
	ws pipeline.Workspace
}

func (r *rewritingStage) Revive(context.Context, pipeline.StageEnv) error {
	r.revived++
	return os.WriteFile(r.ws.ArtifactPath(refRecipe), []byte("revived on another port"), 0o600)
}

// A revived stage that rewrites its output does not stop the stages after it with "content absent or changed":
// its manifest takes the new content, the next stage reads it, and a later run reuses everything. Before, pingcrm
// and microblog could not resume after a failure past the execution stage.
func TestOrchestrator_RevivalThatRewritesAnOutput_ExtraORQ03(t *testing.T) {
	h := newHarness(t)
	c := newChain()
	var sawDirty bool
	failOnce(c.explore, &sawDirty)
	live := &rewritingStage{liveStage: &liveStage{Stage: c.execution}, ws: h.ws}
	// introspect reads the output of the revived stage too, after explore: in pingcrm it stopped with "content
	// absent or changed".
	introspect := stageOf("introspect", refRecipe, pipeline.ArtifactRef{Stage: "introspect", Name: "facts.json",
		FormatVersion: 1})
	stages := []pipeline.Stage{c.ingest, c.analysis, live, c.explore, introspect}

	_, err := h.orchestrator(t, stages...).Run(context.Background())
	require.ErrorIs(t, err, pipeline.ErrStageFailed)

	_, err = h.orchestrator(t, stages...).Run(context.Background())
	require.NoError(t, err, "the stage after the revival runs with the rewritten output")
	assert.Equal(t, 1, live.revived)

	before := c.explore.Calls()
	_, err = h.orchestrator(t, stages...).Run(context.Background())
	require.NoError(t, err)
	assert.Equal(t, before, c.explore.Calls(), "a later run reuses explore: it recorded the inputs it really read")
}
