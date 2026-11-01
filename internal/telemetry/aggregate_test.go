package telemetry_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/camtordev/camtidev/internal/telemetry"
)

// syntheticRecords are known records spanning two UTC days, two stages and two sessions.
func syntheticRecords() []telemetry.UsageRecord {
	day1 := time.Date(2026, 11, 1, 8, 0, 0, 0, time.UTC)
	// 2026-11-01 22:00 in UTC-5 is 2026-11-02 03:00 UTC: the day key must be UTC.
	day2 := time.Date(2026, 11, 1, 22, 0, 0, 0, time.FixedZone("COT", -5*3600))
	return []telemetry.UsageRecord{
		{Time: day1, Stage: "analysis", Model: "m", InputTokens: 100, OutputTokens: 10, CostUSD: 0.5},
		{Time: day1, Stage: "explore", Model: "m", InputTokens: 200, OutputTokens: 20, CostUSD: 0.25},
		{Time: day2, Stage: "explore", Model: "m", InputTokens: 300, OutputTokens: 30, CostUSD: 0.125},
		{Time: day2, Session: "s-1", Model: "m", InputTokens: 400, OutputTokens: 40, CostUSD: 1},
		{Time: day2, Session: "s-2", Model: "m", InputTokens: 500, OutputTokens: 50, CostUSD: 2},
	}
}

func TestOBS02_Aggregate(t *testing.T) {
	tests := []struct {
		name    string
		records []telemetry.UsageRecord
		want    telemetry.CostReport
	}{
		{
			name:    "T-OBS-02.1 known synthetic records give exact totals",
			records: syntheticRecords(),
			want: telemetry.CostReport{
				FormatVersion: telemetry.CostReportFormatVersion,
				Total:         telemetry.Totals{Calls: 5, InputTokens: 1500, OutputTokens: 150, CostUSD: 3.875},
				ByStage: map[string]telemetry.Totals{
					"analysis": {Calls: 1, InputTokens: 100, OutputTokens: 10, CostUSD: 0.5},
					"explore":  {Calls: 2, InputTokens: 500, OutputTokens: 50, CostUSD: 0.375},
				},
				BySession: map[string]telemetry.Totals{
					"s-1": {Calls: 1, InputTokens: 400, OutputTokens: 40, CostUSD: 1},
					"s-2": {Calls: 1, InputTokens: 500, OutputTokens: 50, CostUSD: 2},
				},
				ByDay: map[string]telemetry.Totals{
					"2026-11-01": {Calls: 2, InputTokens: 300, OutputTokens: 30, CostUSD: 0.75},
					"2026-11-02": {Calls: 3, InputTokens: 1200, OutputTokens: 120, CostUSD: 3.125},
				},
			},
		},
		{
			name: "extra no records gives empty non-nil groups",
			want: telemetry.CostReport{
				FormatVersion: telemetry.CostReportFormatVersion,
				ByStage:       map[string]telemetry.Totals{},
				BySession:     map[string]telemetry.Totals{},
				ByDay:         map[string]telemetry.Totals{},
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, telemetry.Aggregate(tc.records))
		})
	}
}

func TestOBS02_DayKey(t *testing.T) {
	local := time.Date(2026, 12, 31, 20, 0, 0, 0, time.FixedZone("COT", -5*3600))
	assert.Equal(t, "2027-01-01", telemetry.DayKey(local))
}
