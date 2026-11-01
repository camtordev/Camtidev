package telemetry_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/camtidev/internal/telemetry"
)

func sampleRecord(stage string, in int64) telemetry.UsageRecord {
	return telemetry.UsageRecord{
		Time: time.Date(2026, 11, 1, 9, 0, 0, 0, time.UTC), Stage: stage, Provider: "anthropic",
		Model: "m", InputTokens: in, OutputTokens: 7, CostUSD: 0.25,
	}
}

func TestOBS01_ExtraFileStoreRoundTrip(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), telemetry.UsageFileName)
	store := telemetry.NewFileStore(path)
	assert.Equal(t, path, store.Path())

	empty, err := store.Load(ctx)
	require.NoError(t, err, "a missing file means no records")
	assert.Empty(t, empty)

	want := []telemetry.UsageRecord{sampleRecord("analysis", 1), sampleRecord("explore", 2)}
	for _, rec := range want {
		require.NoError(t, store.Append(ctx, rec))
	}
	got, err := telemetry.NewFileStore(path).Load(ctx)
	require.NoError(t, err)
	assert.Equal(t, want, got)

	info, err := os.Stat(path)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
}

func TestOBS01_ExtraFileStoreInterruptedWrite(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), telemetry.UsageFileName)
	store := telemetry.NewFileStore(path)
	require.NoError(t, store.Append(ctx, sampleRecord("analysis", 1)))

	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o600)
	require.NoError(t, err)
	_, err = f.WriteString(`{"time":"2026-11-01T09:00:00Z","stage":"exp`)
	require.NoError(t, err)
	require.NoError(t, f.Close())

	got, err := store.Load(ctx)
	require.ErrorIs(t, err, telemetry.ErrMalformedRecord)
	assert.Len(t, got, 1, "valid records are still returned")

	require.NoError(t, store.Append(ctx, sampleRecord("explore", 2)))
	got, err = store.Load(ctx)
	require.ErrorIs(t, err, telemetry.ErrMalformedRecord)
	require.Len(t, got, 2, "the new record does not share a line with the broken tail")
	assert.Equal(t, "explore", got[1].Stage)
}

func TestOBS01_ExtraFileStoreErrors(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	store := telemetry.NewFileStore(filepath.Join(t.TempDir(), telemetry.UsageFileName))
	require.ErrorIs(t, store.Append(ctx, sampleRecord("x", 1)), context.Canceled)
	_, err := store.Load(ctx)
	require.ErrorIs(t, err, context.Canceled)

	dir := telemetry.NewFileStore(t.TempDir())
	require.ErrorIs(t, dir.Append(context.Background(), sampleRecord("x", 1)), telemetry.ErrStore)
	missingDir := telemetry.NewFileStore(filepath.Join(t.TempDir(), "nope", telemetry.UsageFileName))
	require.ErrorIs(t, missingDir.Append(context.Background(), sampleRecord("x", 1)), telemetry.ErrStore)
}
