package telemetry_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/telemetry"
)

// TestOBS01_SQLiteStoreKeepsTheSessionOfEachCall covers CA-OBS-01.2 at the store of the replica: the
// records of two sessions are kept apart and survive reopening the file.
func TestOBS01_SQLiteStoreKeepsTheSessionOfEachCall(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "state.db")
	store, err := telemetry.OpenSQLiteStore(ctx, path)
	require.NoError(t, err)
	day := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	for i, s := range []string{"a", "b", "a"} {
		require.NoError(t, store.Append(ctx, telemetry.UsageRecord{Time: day.Add(time.Duration(i) * time.Minute),
			Stage: "agent", Session: s, Provider: "fake", Model: "m", InputTokens: 100, OutputTokens: 10,
			CostUSD: 0.5}))
	}
	require.NoError(t, store.Close())
	store, err = telemetry.OpenSQLiteStore(ctx, path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = store.Close() })
	recs, err := store.Load(ctx)
	require.NoError(t, err)
	require.Len(t, recs, 3)
	require.Equal(t, day, recs[0].Time)
	r := telemetry.Aggregate(recs)
	require.Equal(t, int64(2), r.BySession["a"].Calls)
	require.Equal(t, int64(1), r.BySession["b"].Calls)
	require.InDelta(t, 1.5, r.ByDay["2026-12-17"].CostUSD, 1e-9)
}
