package telemetry_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/camtidev/internal/telemetry"
	"github.com/camtordev/camtidev/internal/telemetry/telemetrytest"
)

func recorderTime() time.Time { return time.Date(2026, 11, 1, 23, 59, 0, 0, time.UTC) }

func newTestRecorder(t *testing.T, store telemetry.UsageStore, logs *bytes.Buffer) *telemetry.Recorder {
	t.Helper()
	rec, err := telemetry.New(telemetry.Options{
		Store:  store,
		Prices: telemetry.Pricing{"m-fast": {InputPerMillion: 1, OutputPerMillion: 2}},
		Clock:  telemetrytest.NewClock(recorderTime()),
		Logger: telemetry.NewLogger(logs, telemetry.LoggerOptions{Level: slog.LevelDebug}),
	})
	require.NoError(t, err)
	return rec
}

func TestOBS01_ExtraOneRecordPerCall(t *testing.T) {
	store := &telemetrytest.MemoryStore{}
	var logs bytes.Buffer
	rec := newTestRecorder(t, store, &logs)
	calls := []telemetry.UsageRecord{
		{Stage: "analysis", Provider: "anthropic", Model: "m-fast", InputTokens: 1000, OutputTokens: 500},
		{Stage: "explore", Provider: "anthropic", Model: "m-fast", InputTokens: 2000, OutputTokens: 0},
		{Stage: "explore", Provider: "openai", Model: "m-unknown", InputTokens: 10, OutputTokens: 10},
	}
	for _, c := range calls {
		require.NoError(t, rec.Record(context.Background(), c))
	}
	got := store.Records()
	require.Len(t, got, len(calls), "one record per call")
	for i, r := range got {
		assert.Equal(t, calls[i].Stage, r.Stage)
		assert.Equal(t, calls[i].Model, r.Model)
		assert.Equal(t, calls[i].InputTokens, r.InputTokens)
		assert.Equal(t, calls[i].OutputTokens, r.OutputTokens)
		assert.True(t, r.Time.Equal(recorderTime()), "stamped with the injected clock")
	}
	assert.Equal(t, 0.002, got[0].CostUSD)
	assert.Equal(t, 0.002, got[1].CostUSD)
	assert.Zero(t, got[2].CostUSD)
	assert.Contains(t, logs.String(), "no price configured for model")
}

func TestOBS01_ExtraRecordsSeparatedBySession(t *testing.T) {
	store := &telemetrytest.MemoryStore{}
	var logs bytes.Buffer
	rec := newTestRecorder(t, store, &logs)
	ctx := context.Background()
	for _, session := range []string{"s-1", "s-2", "s-1"} {
		require.NoError(t, rec.Record(ctx, telemetry.UsageRecord{
			Session: session, Provider: "anthropic", Model: "m-fast", InputTokens: 100, OutputTokens: 50,
		}))
	}
	report := telemetry.Aggregate(store.Records())
	assert.Equal(t, int64(2), report.BySession["s-1"].Calls)
	assert.Equal(t, int64(1), report.BySession["s-2"].Calls)
	assert.Empty(t, report.ByStage, "agent calls have no stage")
}

func TestOBS01_ExtraRecorderKeepsGivenValues(t *testing.T) {
	store := &telemetrytest.MemoryStore{}
	var logs bytes.Buffer
	rec := newTestRecorder(t, store, &logs)
	given := time.Date(2026, 10, 31, 12, 0, 0, 0, time.FixedZone("COT", -5*3600))
	require.NoError(t, rec.Record(context.Background(), telemetry.UsageRecord{
		Time: given, Model: "m-fast", InputTokens: 1, CostUSD: 0.5,
	}))
	got := store.Records()[0]
	assert.Equal(t, 0.5, got.CostUSD, "a cost already set is kept")
	assert.Equal(t, time.UTC, got.Time.Location())
	assert.True(t, got.Time.Equal(given))
}

func TestOBS01_ExtraRecorderErrors(t *testing.T) {
	_, err := telemetry.New(telemetry.Options{})
	require.ErrorIs(t, err, telemetry.ErrNoStore)

	boom := errors.New("disk full")
	var logs bytes.Buffer
	rec := newTestRecorder(t, &telemetrytest.MemoryStore{Err: boom}, &logs)
	err = rec.Record(context.Background(), telemetry.UsageRecord{Model: "m-fast"})
	require.ErrorIs(t, err, boom)
}

func TestOBS01_ExtraNewDefaults(t *testing.T) {
	rec, err := telemetry.New(telemetry.Options{
		Store: &telemetrytest.MemoryStore{}, Clock: telemetrytest.NewClock(recorderTime()),
	})
	require.NoError(t, err)
	require.NoError(t, rec.Record(context.Background(), telemetry.UsageRecord{Model: "x"}))
}
