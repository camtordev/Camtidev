package telemetry

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"
)

// Sentinel errors of the package.
var (
	// ErrNoStore is returned by New when no UsageStore is given.
	ErrNoStore = errors.New("telemetry: usage store is required")
	// ErrStore wraps a failure reading or writing usage records.
	ErrStore = errors.New("telemetry: usage store failure")
	// ErrMalformedRecord is returned when a stored usage record cannot be decoded.
	ErrMalformedRecord = errors.New("telemetry: malformed usage record")
	// ErrInvalidThreshold is returned when an alert threshold is outside (0, 1].
	ErrInvalidThreshold = errors.New("telemetry: alert threshold must be in (0, 1]")
)

// StageKey is the log attribute key that names the pipeline stage (CA-ORQ-04.1).
const StageKey = "stage"

// UsageRecorder records one LLM call (CA-OBS-01.1, CA-OBS-01.2).
type UsageRecorder interface {
	Record(ctx context.Context, rec UsageRecord) error
}

// UsageStore persists usage records. The CLI uses FileStore; the replica server will use a
// SQLite store implementing the same interface.
type UsageStore interface {
	// Append stores one record.
	Append(ctx context.Context, rec UsageRecord) error
	// Load returns every stored record in insertion order.
	Load(ctx context.Context) ([]UsageRecord, error)
}

// Clock gives the current time; tests inject a controllable one.
type Clock interface {
	Now() time.Time
}

// SystemClock is the Clock backed by the real time, for production wiring only.
type SystemClock struct{}

// Now returns the current real time.
func (SystemClock) Now() time.Time { return time.Now() }

// Options configures the Recorder built by New.
type Options struct {
	// Store keeps the records. Required.
	Store UsageStore
	// Prices are the configured prices per million tokens by model (CA-OBS-01.3).
	Prices Pricing
	// Clock stamps records that arrive without time. Defaults to SystemClock.
	Clock Clock
	// Logger receives debug and warning events. Defaults to a logger that discards.
	Logger *slog.Logger
}

// New builds the Recorder that stamps, prices and stores usage records.
func New(opts Options) (*Recorder, error) {
	if opts.Store == nil {
		return nil, fmt.Errorf("new recorder: %w", ErrNoStore)
	}
	if opts.Clock == nil {
		opts.Clock = SystemClock{}
	}
	if opts.Logger == nil {
		opts.Logger = slog.New(slog.DiscardHandler)
	}
	return &Recorder{store: opts.Store, prices: opts.Prices, clock: opts.Clock, logger: opts.Logger}, nil
}
