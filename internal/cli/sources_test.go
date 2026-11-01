package cli_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/camtidev/internal/cli"
	"github.com/camtordev/camtidev/internal/pipeline"
	"github.com/camtordev/camtidev/internal/telemetry"
)

// writeRun writes run.json for key in the cache.
func writeRun(t *testing.T, cache, key string, started time.Time) {
	t.Helper()
	dir := filepath.Join(cache, "camtidev", key)
	require.NoError(t, os.MkdirAll(dir, 0o750))
	data, err := json.Marshal(pipeline.RunStatus{FormatVersion: pipeline.StatusFormatVersion, RunID: key,
		AnalysisKey: key, StartedAt: started, Stages: []pipeline.StageStatus{}})
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "run.json"), data, 0o600))
}

func fixedCache(dir string) func() (string, error) { return func() (string, error) { return dir, nil } }

func TestWorkspaceStatus(t *testing.T) {
	t0 := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)
	t.Run("the most recent run is reported", func(t *testing.T) {
		cache := t.TempDir()
		writeRun(t, cache, "aaa", t0.Add(time.Hour))
		writeRun(t, cache, "bbb", t0)
		require.NoError(t, os.MkdirAll(filepath.Join(cache, "camtidev", "empty"), 0o750))
		require.NoError(t, os.MkdirAll(filepath.Join(cache, "camtidev", "Not A Key"), 0o750))
		st, err := cli.WorkspaceStatus{CacheDir: fixedCache(cache)}.Status(context.Background())
		require.NoError(t, err)
		assert.Equal(t, "aaa", st.AnalysisKey)
	})
	t.Run("no workspace means no data", func(t *testing.T) {
		_, err := cli.WorkspaceStatus{CacheDir: fixedCache(t.TempDir())}.Status(context.Background())
		assert.ErrorIs(t, err, cli.ErrNoData)
	})
	t.Run("status command reads the workspace", func(t *testing.T) {
		cache := t.TempDir()
		writeRun(t, cache, "ccc", t0)
		h := newHarness(t)
		h.deps.Status = cli.WorkspaceStatus{CacheDir: fixedCache(cache)}
		assert.Equal(t, cli.ExitOK, h.run("status"), h.stderr.String())
		assert.Contains(t, h.stdout.String(), "clave de análisis ccc")
	})
}

func TestWorkspaceCost(t *testing.T) {
	t0 := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)
	t.Run("usage of every workspace is aggregated", func(t *testing.T) {
		cache := t.TempDir()
		for i, key := range []string{"aaa", "bbb"} {
			require.NoError(t, os.MkdirAll(filepath.Join(cache, "camtidev", key), 0o750))
			store := telemetry.NewFileStore(filepath.Join(cache, "camtidev", key, telemetry.UsageFileName))
			require.NoError(t, store.Append(context.Background(), telemetry.UsageRecord{Time: t0, Stage: "explore",
				InputTokens: int64(10 * (i + 1)), OutputTokens: 1}))
		}
		report, err := cli.WorkspaceCost{CacheDir: fixedCache(cache)}.Cost(context.Background())
		require.NoError(t, err)
		assert.Equal(t, int64(30), report.Total.InputTokens)
		assert.Equal(t, int64(2), report.ByStage["explore"].Calls)
	})
	t.Run("no usage means no data", func(t *testing.T) {
		cache := t.TempDir()
		writeRun(t, cache, "aaa", t0)
		_, err := cli.WorkspaceCost{CacheDir: fixedCache(cache)}.Cost(context.Background())
		assert.ErrorIs(t, err, cli.ErrNoData)
	})
}
