package pipeline_test

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/camtidev/internal/pipeline"
	"github.com/camtordev/camtidev/internal/pipeline/pipelinetest"
)

// failOnce makes the stage write part of its work and fail on its first call, as if the process died during
// the exploration; later calls run normally after checking that the directory is clean.
func failOnce(s *pipelinetest.Stage, sawDirty *bool) {
	s.RunFunc = func(ctx context.Context, env pipeline.StageEnv) error {
		entries, err := os.ReadDir(env.Dir)
		if err != nil {
			return err
		}
		if len(entries) > 0 {
			*sawDirty = true
		}
		if s.Calls() == 1 {
			if err := os.WriteFile(env.OutputPath("partial.tmp"), []byte("half"), 0o600); err != nil {
				return err
			}
			return errors.New("killed during exploration")
		}
		return s.WriteOutputs(ctx, env)
	}
}

// TestOrchestrator_ResumeSkipsCompleted_ExtraORQ03_1 checks CA-ORQ-03.1 with fake stages: after an interrupted
// exploration, resuming does not repeat ingest, analysis or execution. Extra test: T-ORQ-03.1 itself is
// type I over F-LAR and is deferred (D-04).
func TestOrchestrator_ResumeSkipsCompleted_ExtraORQ03_1(t *testing.T) {
	h := newHarness(t)
	c := newChain()
	var sawDirty bool
	failOnce(c.explore, &sawDirty)

	_, err := h.orchestrator(t, c.stages()...).Run(context.Background())
	require.ErrorIs(t, err, pipeline.ErrStageFailed)
	first, err := h.ws.ReadStatus(context.Background())
	require.NoError(t, err)

	h.events = &pipelinetest.Recorder{}
	st, err := h.orchestrator(t, c.stages()...).Run(context.Background())
	require.NoError(t, err)

	assert.Equal(t, []int{1, 1, 1, 2}, c.calls(), "only explore runs again")
	assert.Equal(t, []string{
		"stage_skipped:ingest", "stage_skipped:analysis", "stage_skipped:execution",
		"stage_started:explore", "stage_finished:explore",
	}, h.events.Trace())
	for i := range 3 {
		assert.Equal(t, first.Stages[i], st.Stages[i], "skipped stage keeps the timings of the run that did it")
	}
	assert.Equal(t, pipeline.StateCompleted, st.Stages[3].State)
}

// TestOrchestrator_ResumeRestartsClean_ExtraORQ03_2 checks CA-ORQ-03.2 with fake stages: the interrupted
// exploration restarts from an empty directory and the result equals an uninterrupted run. Extra test:
// T-ORQ-03.2 itself is type I over F-LAR and is deferred (D-04).
func TestOrchestrator_ResumeRestartsClean_ExtraORQ03_2(t *testing.T) {
	reference := newHarness(t)
	_, err := reference.orchestrator(t, newChain().stages()...).Run(context.Background())
	require.NoError(t, err)

	h := newHarness(t)
	c := newChain()
	var sawDirty bool
	failOnce(c.explore, &sawDirty)
	_, err = h.orchestrator(t, c.stages()...).Run(context.Background())
	require.Error(t, err)
	assert.FileExists(t, h.ws.ArtifactPath(pipeline.ArtifactRef{Stage: "explore", Name: "partial.tmp"}))

	_, err = h.orchestrator(t, c.stages()...).Run(context.Background())
	require.NoError(t, err)

	assert.False(t, sawDirty, "explore must restart from an empty directory")
	assert.NoFileExists(t, h.ws.ArtifactPath(pipeline.ArtifactRef{Stage: "explore", Name: "partial.tmp"}))
	assert.Equal(t, canonicalTree(t, reference.ws), canonicalTree(t, h.ws))
}

// TestOrchestrator_ResumeKilledProcess_ExtraORQ03 simulates a process killed mid-stage: run.json still says
// "running" and the stage directory has files but no manifest. Resuming reruns only that stage, cleanly.
func TestOrchestrator_ResumeKilledProcess_ExtraORQ03(t *testing.T) {
	reference := newHarness(t)
	_, err := reference.orchestrator(t, newChain().stages()...).Run(context.Background())
	require.NoError(t, err)

	h := newHarness(t)
	c := newChain()
	_, err = h.orchestrator(t, c.ingest, c.analysis, c.execution).Run(context.Background())
	require.NoError(t, err)
	require.NoError(t, os.MkdirAll(h.ws.StageDir("explore"), 0o750))
	require.NoError(t, os.WriteFile(h.ws.ArtifactPath(refStates), []byte("truncated"), 0o600))

	_, err = h.orchestrator(t, c.stages()...).Run(context.Background())
	require.NoError(t, err)
	assert.Equal(t, []int{1, 1, 1, 1}, c.calls())
	assert.Equal(t, canonicalTree(t, reference.ws), canonicalTree(t, h.ws))
}

// TestOrchestrator_ResumeInvalidation_ExtraORQ03 checks that resuming never reuses an artifact that no longer
// matches: a changed upstream output, a tampered own output or a new output format version rerun the stage.
func TestOrchestrator_ResumeInvalidation_ExtraORQ03(t *testing.T) {
	cases := []struct {
		name   string
		change func(t *testing.T, h *harness, c chain)
		calls  []int
	}{
		{name: "ORQ-03/no change skips everything", change: func(*testing.T, *harness, chain) {},
			calls: []int{1, 1, 1, 1}},
		{name: "ORQ-03/upstream output changed reruns downstream", change: changeAnalysisOutput,
			calls: []int{1, 2, 2, 2}},
		{name: "ORQ-03/tampered output reruns stage only", change: tamperExploreOutput,
			calls: []int{1, 1, 1, 2}},
		{name: "ORQ-03/new output format reruns stage", change: bumpExploreFormat, calls: []int{1, 1, 1, 2}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t)
			c := newChain()
			_, err := h.orchestrator(t, c.stages()...).Run(context.Background())
			require.NoError(t, err)
			tc.change(t, h, c)
			_, err = h.orchestrator(t, c.stages()...).Run(context.Background())
			require.NoError(t, err)
			assert.Equal(t, tc.calls, c.calls())
		})
	}
}

func changeAnalysisOutput(t *testing.T, h *harness, c chain) {
	t.Helper()
	require.NoError(t, os.Remove(h.ws.ArtifactPath(pipeline.ArtifactRef{Stage: "analysis", Name: ".manifest.json"})))
	c.analysis.RunFunc = func(_ context.Context, env pipeline.StageEnv) error {
		return os.WriteFile(env.OutputPath(refFacts.Name), []byte("new facts"), 0o600)
	}
}

func tamperExploreOutput(t *testing.T, h *harness, _ chain) {
	t.Helper()
	require.NoError(t, os.WriteFile(h.ws.ArtifactPath(refStates), []byte("edited"), 0o600))
}

func bumpExploreFormat(t *testing.T, _ *harness, c chain) {
	t.Helper()
	c.explore.Out = []pipeline.ArtifactRef{{Stage: "explore", Name: "states.json", FormatVersion: 2}}
}
