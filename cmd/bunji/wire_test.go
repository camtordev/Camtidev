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
