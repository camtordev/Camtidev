package main

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/telemetry"
)

// TestOBS01_CostCommand covers CA-OBS-01.2 and CA-OBS-01.3 at the command: the replica reports the
// calls of the agent by session and by day, as text and as JSON.
func TestOBS01_CostCommand(t *testing.T) {
	cfg := writeConfig(t, "version: 1\npublic_url: http://replica.test/\n")
	ctx := context.Background()
	store, err := telemetry.OpenSQLiteStore(ctx, filepath.Join(filepath.Dir(cfg), "replica.db"))
	require.NoError(t, err)
	day := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	for i, s := range []string{"ses_a", "ses_a", "ses_b"} {
		require.NoError(t, store.Append(ctx, telemetry.UsageRecord{Time: day.Add(time.Duration(i) * time.Hour),
			Stage: "agent", Session: s, Provider: "fake", Model: "m", InputTokens: 100, OutputTokens: 10,
			CostUSD: 0.5}))
	}
	require.NoError(t, store.Close())

	e, out, errb := testEnv(nil)
	require.Equal(t, 0, run(ctx, []string{"cost", "--config", cfg}, e), errb.String())
	assert.Contains(t, out.String(), "ses_a")
	assert.Contains(t, out.String(), "ses_b")
	assert.Contains(t, out.String(), "2026-12-17")

	out.Reset()
	require.Equal(t, 0, run(ctx, []string{"cost", "--config", cfg, "--json"}, e), errb.String())
	var report telemetry.CostReport
	require.NoError(t, json.Unmarshal(out.Bytes(), &report))
	assert.EqualValues(t, 3, report.Total.Calls)
	assert.EqualValues(t, 2, report.BySession["ses_a"].Calls)
	assert.InDelta(t, 1.5, report.Total.CostUSD, 1e-9)
	assert.EqualValues(t, 3, report.ByDay["2026-12-17"].Calls)

	assert.Equal(t, 1, run(ctx, []string{"cost"}, e), "--config is required")
}

func TestREP09_OAuthUpstreamOption(t *testing.T) {
	none, err := serveOptions{}.loginSimulator()
	require.NoError(t, err)
	assert.Nil(t, none, "no login simulator without --oauth-upstream")
	_, err = serveOptions{oauth: "ftp://x"}.loginSimulator()
	require.Error(t, err)
	_, err = serveOptions{oauth: "http://oidc:8080"}.loginSimulator()
	require.Error(t, err, "oauth.json comes from the package")
	login, err := serveOptions{oauth: "http://oidc:8080", pkg: t.TempDir()}.loginSimulator()
	require.NoError(t, err)
	assert.Equal(t, "oidc:8080", login.Upstream.Host)
	assert.Empty(t, login.Providers)
}
