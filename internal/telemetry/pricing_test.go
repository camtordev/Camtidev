package telemetry_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/camtordev/camtidev/internal/telemetry"
)

func TestOBS01_PricingCost(t *testing.T) {
	prices := telemetry.Pricing{
		"test-model":  {InputPerMillion: 3, OutputPerMillion: 15},
		"cheap-model": {InputPerMillion: 0.25, OutputPerMillion: 1.25},
	}
	tests := []struct {
		name     string
		model    string
		in, out  int64
		want     float64
		wantKnow bool
	}{
		{"T-OBS-01.3 one million in and out", "test-model", 1_000_000, 1_000_000, 18, true},
		{"T-OBS-01.3 fractional cost", "test-model", 1_500, 200, 0.0075, true},
		{"T-OBS-01.3 fractional prices", "cheap-model", 2_000_000, 400_000, 1, true},
		{"extra zero tokens", "test-model", 0, 0, 0, true},
		{"extra unknown model costs 0", "other", 1_000, 1_000, 0, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, known := prices.Cost(tc.model, tc.in, tc.out)
			assert.Equal(t, tc.want, got)
			assert.Equal(t, tc.wantKnow, known)
		})
	}
}
