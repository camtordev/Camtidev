package telemetry

import (
	"context"
	"fmt"
	"log/slog"
)

// Recorder is the UsageRecorder built by New. It is safe for concurrent use when its store is.
type Recorder struct {
	store  UsageStore
	prices Pricing
	clock  Clock
	logger *slog.Logger
}

var _ UsageRecorder = (*Recorder)(nil)

// Record stamps the record with the clock time when it has none, computes its estimated cost
// from the configured prices when it has none (CA-OBS-01.3) and appends it to the store.
func (r *Recorder) Record(ctx context.Context, rec UsageRecord) error {
	if rec.Time.IsZero() {
		rec.Time = r.clock.Now()
	}
	rec.Time = rec.Time.UTC()
	if rec.CostUSD == 0 {
		cost, ok := r.prices.Cost(rec.Model, rec.InputTokens, rec.OutputTokens)
		if !ok {
			r.logger.WarnContext(ctx, "no price configured for model; cost recorded as 0",
				slog.String(StageKey, rec.Stage), slog.String("model", rec.Model))
		}
		rec.CostUSD = cost
	}
	if err := r.store.Append(ctx, rec); err != nil {
		return fmt.Errorf("record usage: %w", err)
	}
	r.logger.DebugContext(ctx, "usage recorded",
		slog.String(StageKey, rec.Stage), slog.String("session", rec.Session),
		slog.String("model", rec.Model), slog.Int64("inputTokens", rec.InputTokens),
		slog.Int64("outputTokens", rec.OutputTokens), slog.Float64("costUsd", rec.CostUSD))
	return nil
}
