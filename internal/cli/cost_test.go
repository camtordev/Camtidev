package cli_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/camtidev/internal/cli"
	"github.com/camtordev/camtidev/internal/cli/clitest"
	"github.com/camtordev/camtidev/internal/telemetry"
)

func sampleCost() telemetry.CostReport {
	explore := telemetry.Totals{Calls: 3, InputTokens: 3000, OutputTokens: 600, CostUSD: 0.042}
	analysis := telemetry.Totals{Calls: 1, InputTokens: 1000, OutputTokens: 200, CostUSD: 0.008}
	total := telemetry.Totals{Calls: 4, InputTokens: 4000, OutputTokens: 800, CostUSD: 0.05}
	return telemetry.CostReport{
		FormatVersion: 1,
		Total:         total,
		ByStage:       map[string]telemetry.Totals{"explore": explore, "analysis": analysis},
		BySession:     map[string]telemetry.Totals{"s-1": analysis},
		ByDay:         map[string]telemetry.Totals{"2026-11-01": total},
	}
}

func TestCostJSON(t *testing.T) {
	t.Run("T-CLI-05.3 cost --json validates against its schema", func(t *testing.T) {
		h := newHarness(t)
		h.deps.Cost = clitest.CostStub{Report: sampleCost()}

		require.Equal(t, cli.ExitOK, h.run("cost", "--json"), h.stderr.String())

		var got telemetry.CostReport
		require.NoError(t, json.Unmarshal(h.stdout.Bytes(), &got), "stdout must be only JSON")
		assert.Equal(t, sampleCost(), got)
		validateAgainstSchema(t, "cost.schema.json", h.stdout.Bytes())
	})
}

func TestCostHuman(t *testing.T) {
	h := newHarness(t)
	h.deps.Cost = clitest.CostStub{Report: sampleCost()}

	require.Equal(t, cli.ExitOK, h.run("--lang", "en", "cost"), h.stderr.String())
	out := h.stdout.String()
	for _, w := range []string{"4 calls", "4000", "800", "0.0500", "analysis", "explore", "s-1", "2026-11-01"} {
		assert.Contains(t, out, w)
	}
	assert.Less(t, strings.Index(out, "analysis"), strings.Index(out, "explore"), "stages are sorted")
	assert.NotContains(t, out, "cli.")
}

func TestCostNoData(t *testing.T) {
	h := newHarness(t)
	assert.Equal(t, cli.ExitUsage, h.run("--lang", "en", "cost"))
	assert.Contains(t, h.stderr.String(), "no usage has been recorded")
}
