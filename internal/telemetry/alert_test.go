package telemetry_test

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/camtidev/internal/telemetry"
	"github.com/camtordev/camtidev/internal/telemetry/telemetrytest"
)

// statusView stands for the run status that the CLI shows (pipeline.RunStatus.Warnings).
type statusView struct {
	Warnings []string `json:"warnings,omitempty"`
}

func TestOBS03_ConsumptionAlert(t *testing.T) {
	tests := []struct {
		name      string
		limit     float64
		threshold float64
		used      float64
		wantAlert bool
	}{
		{"T-OBS-03.1 limit 10 consumption 8 warns with the default threshold", 10, 0, 8, true},
		{"extra below the threshold does not warn", 10, 0, 7.99, false},
		{"extra configurable threshold", 10, 0.5, 5, true},
		{"extra no limit never warns", 0, 0, 1000, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var logs bytes.Buffer
			alerter, err := telemetry.NewAlerter(telemetry.AlertOptions{
				DailyLimit: tc.limit, Threshold: tc.threshold,
				Clock:  telemetrytest.NewClock(time.Date(2026, 11, 1, 15, 0, 0, 0, time.UTC)),
				Logger: telemetry.NewLogger(&logs, telemetry.LoggerOptions{}),
			})
			require.NoError(t, err)
			_, raised := alerter.Check(context.Background(), tc.used)
			assert.Equal(t, tc.wantAlert, raised)

			status, err := json.Marshal(statusView{Warnings: alerter.Warnings()})
			require.NoError(t, err)
			if !tc.wantAlert {
				assert.Empty(t, logs.String())
				assert.JSONEq(t, `{}`, string(status))
				return
			}
			var line map[string]any
			require.NoError(t, json.Unmarshal(logs.Bytes(), &line), "warning logged as a JSON line")
			assert.Equal(t, "WARN", line[slog.LevelKey])
			assert.Equal(t, "consumption_alert", line["event"])
			require.Len(t, alerter.Warnings(), 1)
			assert.Contains(t, string(status), alerter.Warnings()[0], "warning visible in status")
		})
	}
}

func TestOBS03_AlertText(t *testing.T) {
	alert, ok := telemetry.CheckDailyLimit("2026-11-01", 10, 8, telemetry.DefaultAlertThreshold)
	require.True(t, ok)
	assert.Equal(t, "daily consumption 8 of 10 reached 80% of the limit on 2026-11-01", alert.String())
}

func TestOBS03_AlertOncePerDay(t *testing.T) {
	var logs bytes.Buffer
	clock := telemetrytest.NewClock(time.Date(2026, 11, 1, 23, 0, 0, 0, time.UTC))
	alerter, err := telemetry.NewAlerter(telemetry.AlertOptions{
		DailyLimit: 10, Clock: clock, Logger: telemetry.NewLogger(&logs, telemetry.LoggerOptions{}),
	})
	require.NoError(t, err)
	ctx := context.Background()
	_, first := alerter.Check(ctx, 8)
	_, again := alerter.Check(ctx, 9)
	assert.True(t, first)
	assert.True(t, again, "the alert stays active")
	clock.Advance(2 * time.Hour)
	_, nextDay := alerter.Check(ctx, 8)
	assert.True(t, nextDay)
	assert.Equal(t, 2, strings.Count(logs.String(), "\n"), "one warning per UTC day")
	require.Len(t, alerter.Warnings(), 2)
	assert.Contains(t, alerter.Warnings()[1], "2026-11-02")
}

func TestOBS03_InvalidThreshold(t *testing.T) {
	for _, th := range []float64{-0.1, 1.5} {
		_, err := telemetry.NewAlerter(telemetry.AlertOptions{DailyLimit: 10, Threshold: th})
		require.ErrorIs(t, err, telemetry.ErrInvalidThreshold)
	}
	a, err := telemetry.NewAlerter(telemetry.AlertOptions{
		DailyLimit: 10, Clock: telemetrytest.NewClock(time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)),
	})
	require.NoError(t, err)
	_, ok := a.Check(context.Background(), 1)
	assert.False(t, ok)
}
