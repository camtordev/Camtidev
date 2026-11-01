package cli_test

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/camtidev/internal/cli"
	"github.com/camtordev/camtidev/internal/cli/clitest"
	"github.com/camtordev/camtidev/internal/pipeline"
)

func ptr[T any](v T) *T { return &v }

func sampleRun() pipeline.RunStatus {
	start := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)
	return pipeline.RunStatus{
		FormatVersion: pipeline.StatusFormatVersion,
		RunID:         "run-1",
		AnalysisKey:   "f-cmp@abc123",
		StartedAt:     start,
		Stages: []pipeline.StageStatus{
			{Name: "ingest", State: pipeline.StateCompleted, StartedAt: ptr(start),
				FinishedAt: ptr(start.Add(1500 * time.Millisecond)), DurationMs: 1500},
			{Name: "analysis", State: pipeline.StateFailed, StartedAt: ptr(start.Add(2 * time.Second)),
				FinishedAt: ptr(start.Add(3 * time.Second)), DurationMs: 1000,
				Reason: "stack not detected", LogPath: "logs/analysis.log"},
			{Name: "execution", State: pipeline.StatePending},
		},
		Warnings: []string{"consumption at 80% of budget"},
	}
}

func TestStatusJSON(t *testing.T) {
	t.Run("T-CLI-05.3 status --json validates against its schema", func(t *testing.T) {
		h := newHarness(t)
		h.deps.Status = clitest.StatusStub{Run: sampleRun()}

		require.Equal(t, cli.ExitOK, h.run("status", "--json"), h.stderr.String())

		var got pipeline.RunStatus
		require.NoError(t, json.Unmarshal(h.stdout.Bytes(), &got), "stdout must be only JSON")
		assert.Equal(t, sampleRun(), got)
		assert.Empty(t, h.stderr.String())
		validateAgainstSchema(t, "status.schema.json", h.stdout.Bytes())
	})
}

func TestStatusHuman(t *testing.T) {
	tests := []struct {
		lang string
		want []string
	}{
		{"es", []string{"run-1", "f-cmp@abc123", "ingest", "completada", "1500 ms", "analysis", "fallida",
			"stack not detected", "logs/analysis.log", "execution", "pendiente", "consumption at 80% of budget"}},
		{"en", []string{"run-1", "ingest", "completed", "analysis", "failed", "execution", "pending"}},
	}
	for _, tc := range tests {
		t.Run("T-CLI-06.1 status in "+tc.lang, func(t *testing.T) {
			h := newHarness(t)
			h.deps.Status = clitest.StatusStub{Run: sampleRun()}

			require.Equal(t, cli.ExitOK, h.run("--lang", tc.lang, "status"), h.stderr.String())
			for _, w := range tc.want {
				assert.Contains(t, h.stdout.String(), w)
			}
			assert.NotContains(t, h.stdout.String(), "cli.")
		})
	}
}

func TestStatusNoRun(t *testing.T) {
	h := newHarness(t)
	h.deps.Status = clitest.StatusStub{Err: cli.ErrNoData}

	assert.Equal(t, cli.ExitUsage, h.run("status", "--json"))
	assert.Empty(t, h.stdout.String(), "no partial JSON on failure")
	assert.Contains(t, h.stderr.String(), "no hay ninguna ejecución registrada")
}

func TestStatusSourceError(t *testing.T) {
	h := newHarness(t)
	h.deps.Status = clitest.StatusStub{Err: errors.New("disk on fire")}

	assert.Equal(t, cli.ExitUsage, h.run("status"))
	assert.Contains(t, h.stderr.String(), "disk on fire")
}
