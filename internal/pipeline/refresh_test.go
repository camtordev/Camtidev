package pipeline_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/pipeline"
	"github.com/camtordev/bunji/internal/pipeline/pipelinetest"
)

// refreshing is a stage that runs on every run, like the review stage that rereads review.yml (HU-REG-03).
type refreshing struct{ *pipelinetest.Stage }

func (refreshing) Refresh() bool { return true }

// A Refresher stage runs again on a second run; the stages before it are reused, and so is the stage after
// it because its outputs did not change.
func TestOrchestrator_RefresherRunsEveryTime(t *testing.T) {
	h := newHarness(t)
	c := newChain()
	review := refreshing{stageOf("review", refStates, refPublished)}
	pack := stageOf("package", refPublished, refPackage)
	stages := append(c.stages(), review, pack)

	_, err := h.orchestrator(t, stages...).Run(context.Background())
	require.NoError(t, err)
	h.events = &pipelinetest.Recorder{}
	_, err = h.orchestrator(t, stages...).Run(context.Background())
	require.NoError(t, err)

	assert.Equal(t, []int{1, 1, 1, 1}, c.calls())
	assert.Equal(t, 2, review.Calls())
	assert.Equal(t, 1, pack.Calls())
	assert.Contains(t, h.events.Trace(), "stage_started:review")
	assert.Contains(t, h.events.Trace(), "stage_skipped:package")
}

var (
	refPublished = pipeline.ArtifactRef{Stage: "review", Name: "published.json", FormatVersion: 1}
	refPackage   = pipeline.ArtifactRef{Stage: "package", Name: "package.tar", FormatVersion: 1}
)
