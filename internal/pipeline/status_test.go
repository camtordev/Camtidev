package pipeline_test

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/camtidev/internal/pipeline"
)

// TestOrchestrator_StatusStatesAndDurations_ExtraORQ01_1 checks CA-ORQ-01.1 with fake stages: while the run is
// in progress run.json shows completed, running and pending stages, and at the end every stage has its
// duration. Extra test: T-ORQ-01.1 itself is type I over F-LAR and is deferred (D-04).
func TestOrchestrator_StatusStatesAndDurations_ExtraORQ01_1(t *testing.T) {
	h := newHarness(t)
	c := newChain()
	var during pipeline.RunStatus
	c.analysis.RunFunc = func(ctx context.Context, env pipeline.StageEnv) error {
		var err error
		during, err = env.Workspace.ReadStatus(ctx)
		if err != nil {
			return err
		}
		return c.analysis.WriteOutputs(ctx, env)
	}

	st, err := h.orchestrator(t, c.stages()...).Run(context.Background())
	require.NoError(t, err)

	assert.Equal(t, []pipeline.StageState{
		pipeline.StateCompleted, pipeline.StateRunning, pipeline.StatePending, pipeline.StatePending,
	}, states(during))
	assert.Equal(t, "run-test", st.RunID)
	assert.Equal(t, "key-1", st.AnalysisKey)
	assert.Equal(t, t0, st.StartedAt)
	require.NotNil(t, st.FinishedAt)
	for _, s := range st.Stages {
		assert.Equal(t, pipeline.StateCompleted, s.State, s.Name)
		require.NotNil(t, s.StartedAt, s.Name)
		require.NotNil(t, s.FinishedAt, s.Name)
		assert.Equal(t, int64(1000), s.DurationMs, "the fake clock advances 1s per reading")
		assert.Equal(t, s.FinishedAt.Sub(*s.StartedAt).Milliseconds(), s.DurationMs)
	}
	persisted, err := h.ws.ReadStatus(context.Background())
	require.NoError(t, err)
	assert.Equal(t, st, persisted, "run.json holds the returned status")
	assert.Equal(t, []string{
		"stage_started:ingest", "stage_finished:ingest", "stage_started:analysis", "stage_finished:analysis",
		"stage_started:execution", "stage_finished:execution", "stage_started:explore", "stage_finished:explore",
	}, h.events.Trace())
}

// TestOrchestrator_StatusFailure_ExtraORQ01_2 checks CA-ORQ-01.2 with fake stages: a failed stage shows the
// reason and the path of its logs, and the log file has JSON lines with the stage. Extra test: T-ORQ-01.2
// itself is type I over F-INC and is deferred (D-04).
func TestOrchestrator_StatusFailure_ExtraORQ01_2(t *testing.T) {
	h := newHarness(t)
	c := newChain()
	c.execution.RunFunc = func(ctx context.Context, env pipeline.StageEnv) error {
		env.Logger.InfoContext(ctx, "starting containers")
		return errors.New("app did not start: port 8000 closed")
	}

	st, err := h.orchestrator(t, c.stages()...).Run(context.Background())
	require.ErrorIs(t, err, pipeline.ErrStageFailed)

	assert.Equal(t, []pipeline.StageState{
		pipeline.StateCompleted, pipeline.StateCompleted, pipeline.StateFailed, pipeline.StatePending,
	}, states(st))
	failed := st.Stages[2]
	assert.Contains(t, failed.Reason, "app did not start: port 8000 closed")
	assert.Equal(t, h.ws.LogPath("execution"), failed.LogPath)
	assert.Equal(t, int64(1000), failed.DurationMs)
	assert.Zero(t, c.explore.Calls())
	events := h.events.Events()
	last := events[len(events)-1]
	assert.Equal(t, pipeline.EventStageFailed, last.Kind)
	assert.Contains(t, last.Err, "port 8000 closed")

	lines := logLines(t, failed.LogPath)
	require.Len(t, lines, 3)
	assert.Equal(t, []string{"stage started", "starting containers", "stage failed"}, msgs(lines))
	for _, l := range lines {
		assert.Equal(t, "execution", l["stage"])
		assert.Contains(t, l, "time")
		assert.Contains(t, l, "level")
	}
}

// TestOrchestrator_Canceled_ExtraORQ01 checks that a canceled context marks the running stage as failed and
// that a canceled context before a stage leaves it pending.
func TestOrchestrator_Canceled_ExtraORQ01(t *testing.T) {
	h := newHarness(t)
	c := newChain()
	ctx, cancel := context.WithCancel(context.Background())
	c.analysis.RunFunc = func(ctx context.Context, _ pipeline.StageEnv) error {
		cancel()
		return ctx.Err()
	}
	st, err := h.orchestrator(t, c.stages()...).Run(ctx)
	require.ErrorIs(t, err, context.Canceled)
	assert.Equal(t, []pipeline.StageState{
		pipeline.StateCompleted, pipeline.StateFailed, pipeline.StatePending, pipeline.StatePending,
	}, states(st))

	st, err = h.orchestrator(t, c.stages()...).Run(ctx)
	require.ErrorIs(t, err, context.Canceled)
	assert.Equal(t, pipeline.StatePending, st.Stages[0].State)
	_, err = h.ws.ReadStatus(ctx)
	require.ErrorIs(t, err, context.Canceled)
}

func TestWorkspace_ReadStatusMissing_ExtraORQ01(t *testing.T) {
	h := newHarness(t)
	_, err := h.ws.ReadStatus(context.Background())
	require.ErrorIs(t, err, pipeline.ErrNoStatus)

	require.NoError(t, os.MkdirAll(h.ws.Root(), 0o750))
	require.NoError(t, os.WriteFile(h.ws.StatusPath(), []byte("{"), 0o600))
	_, err = h.ws.ReadStatus(context.Background())
	require.Error(t, err)
	assert.NotErrorIs(t, err, pipeline.ErrNoStatus)
}

func states(st pipeline.RunStatus) []pipeline.StageState {
	out := make([]pipeline.StageState, len(st.Stages))
	for i, s := range st.Stages {
		out[i] = s.State
	}
	return out
}

func logLines(t *testing.T, path string) []map[string]any {
	t.Helper()
	f, err := os.Open(path)
	require.NoError(t, err)
	defer func() { _ = f.Close() }()
	var lines []map[string]any
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		var l map[string]any
		require.NoError(t, json.Unmarshal(sc.Bytes(), &l), "each log line is JSON")
		lines = append(lines, l)
	}
	require.NoError(t, sc.Err())
	return lines
}

func msgs(lines []map[string]any) []string {
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i], _ = l["msg"].(string)
	}
	return out
}
