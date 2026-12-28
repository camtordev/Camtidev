package main

import (
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/llm"
)

// stubGateway is an LLM gateway that is never called.
type stubGateway struct{ llm.Gateway }

// TestEJE03_WiredRepairAgentHasIterations: with an LLM the engine gets the repair agent and a positive limit of
// iterations; without a limit the agent would never run (HU-EJE-03). Without an LLM there is no agent.
func TestEJE03_WiredRepairAgentHasIterations(t *testing.T) {
	with := executionDeps(nil, stubGateway{}, slog.New(slog.DiscardHandler))
	require.NotNil(t, with.Repairer)
	assert.Positive(t, with.MaxRepairs)

	without := executionDeps(nil, nil, slog.New(slog.DiscardHandler))
	assert.Nil(t, without.Repairer)
}

// HU-EJE-03: the Guide that prepares the repairs is wired with and without an LLM; without one it tries the candidates
// of Bunji in order.
func TestEJE03_WiredGuide(t *testing.T) {
	assert.NotNil(t, executionDeps(nil, stubGateway{}, slog.New(slog.DiscardHandler)).Guide)
	assert.NotNil(t, executionDeps(nil, nil, slog.New(slog.DiscardHandler)).Guide)
}
