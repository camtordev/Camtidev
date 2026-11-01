package pipeline_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/camtidev/internal/pipeline"
	"github.com/camtordev/camtidev/internal/pipeline/pipelinetest"
)

// TestOrchestrator_T_ORQ_02_2 runs the exploration without valid execution artifacts (CA-ORQ-02.2): the
// stage does not start and the error names the missing artifact.
func TestOrchestrator_T_ORQ_02_2(t *testing.T) {
	cases := []struct {
		name    string
		prepare func(t *testing.T, h *harness)
		detail  string
	}{
		{name: "T-ORQ-02.2/no execution stage", prepare: func(*testing.T, *harness) {}, detail: "has not completed"},
		{name: "T-ORQ-02.2/execution interrupted without manifest", prepare: interruptedExecution,
			detail: "has not completed"},
		{name: "T-ORQ-02.2/execution artifact tampered", prepare: tamperedExecution, detail: "absent or changed"},
		{name: "T-ORQ-02.2/execution artifact in old format", prepare: oldFormatExecution, detail: "found format v0"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t)
			tc.prepare(t, h)
			explore := newChain().explore
			st, err := h.orchestrator(t, explore).Run(context.Background())

			require.ErrorIs(t, err, pipeline.ErrMissingInput)
			assert.Contains(t, err.Error(), "execution/recipe.json@v1")
			assert.Contains(t, err.Error(), tc.detail)
			assert.Zero(t, explore.Calls(), "explore must not start")
			require.Len(t, st.Stages, 1)
			assert.Equal(t, pipeline.StateFailed, st.Stages[0].State)
			assert.Contains(t, st.Stages[0].Reason, "execution/recipe.json@v1")
			assert.Nil(t, st.Stages[0].StartedAt)
			assert.Equal(t, []string{"stage_failed:explore"}, h.events.Trace())
			assert.NoDirExists(t, h.ws.StageDir("explore"))
		})
	}
}

// interruptedExecution leaves an execution directory with the artifact but no manifest.
func interruptedExecution(t *testing.T, h *harness) {
	t.Helper()
	require.NoError(t, os.MkdirAll(h.ws.StageDir("execution"), 0o750))
	require.NoError(t, os.WriteFile(h.ws.ArtifactPath(refRecipe), []byte("{}"), 0o600))
}

// tamperedExecution completes the chain up to execution and then changes the recipe on disk.
func tamperedExecution(t *testing.T, h *harness) {
	t.Helper()
	c := newChain()
	_, err := h.orchestrator(t, c.ingest, c.analysis, c.execution).Run(context.Background())
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(h.ws.ArtifactPath(refRecipe), []byte("edited"), 0o600))
	h.events = &pipelinetest.Recorder{}
}

// oldFormatExecution writes a valid execution manifest whose recipe has a format version the explorer does not
// read.
func oldFormatExecution(t *testing.T, h *harness) {
	t.Helper()
	c := newChain()
	_, err := h.orchestrator(t, c.ingest, c.analysis, c.execution).Run(context.Background())
	require.NoError(t, err)
	m, err := h.ws.ReadManifest(context.Background(), "execution")
	require.NoError(t, err)
	m.Outputs[0].FormatVersion = 0
	writeManifest(t, filepath.Join(h.ws.StageDir("execution"), ".manifest.json"), m)
	h.events = &pipelinetest.Recorder{}
}

func writeManifest(t *testing.T, path string, m pipeline.Manifest) {
	t.Helper()
	data, err := json.MarshalIndent(m, "", "  ")
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(path, data, 0o600))
}
