package cli_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/cli"
	"github.com/camtordev/bunji/internal/config"
	"github.com/camtordev/bunji/internal/ingest"
)

func wiredGenerator(t *testing.T, wire cli.WireFunc) *cli.LocalGenerator {
	t.Helper()
	cache := t.TempDir()
	ing, err := ingest.New(ingest.Options{ToolVersion: "test"})
	require.NoError(t, err)
	return cli.NewGenerator(cli.GeneratorDeps{Ingestor: ing, CacheDir: func() (string, error) { return cache, nil },
		Wire: wire})
}

// TestEJE09_WireRunsOncePerRunBeforeTheStages: the generator asks for the wiring of each run with the config and
// the workspace of the run, and sweeps the sandboxes of earlier runs before it starts (CA-EJE-09.3).
func TestEJE09_WireRunsOncePerRunBeforeTheStages(t *testing.T) {
	var got []cli.WireRequest
	swept := 0
	gen := wiredGenerator(t, func(_ context.Context, req cli.WireRequest) (cli.Wiring, error) {
		got = append(got, req)
		return cli.Wiring{Sweep: func(context.Context) ([]string, error) { swept++; return []string{"old"}, nil }}, nil
	})
	cfg := config.Config{Language: "en"}
	res, err := gen.Generate(t.Context(), cli.GenerateRequest{Path: gitRepo(t), Config: cfg})
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, "en", got[0].Config.Language)
	assert.Equal(t, res.Workspace, got[0].Workspace)
	assert.Equal(t, res.Identity.RepoID, got[0].RepoID)
	assert.Equal(t, 1, swept)
}

// TestEJE09_FailedSweepDoesNotStopTheRun: a sweep that fails is only logged.
func TestEJE09_FailedSweepDoesNotStopTheRun(t *testing.T) {
	gen := wiredGenerator(t, func(context.Context, cli.WireRequest) (cli.Wiring, error) {
		return cli.Wiring{Sweep: func(context.Context) ([]string, error) { return nil, errors.New("no docker") }}, nil
	})
	_, err := gen.Generate(t.Context(), cli.GenerateRequest{Path: gitRepo(t)})
	require.NoError(t, err)
}

// TestWireErrorStopsTheRun: a wiring that cannot be built (a missing API key, say) ends the run before any stage.
func TestWireErrorStopsTheRun(t *testing.T) {
	boom := errors.New("llm gateway: missing key")
	gen := wiredGenerator(t, func(context.Context, cli.WireRequest) (cli.Wiring, error) { return cli.Wiring{}, boom })
	_, err := gen.Generate(t.Context(), cli.GenerateRequest{Path: gitRepo(t)})
	require.ErrorIs(t, err, boom)
}
