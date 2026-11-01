package telemetry

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"sync"
)

// DefaultAlertThreshold is the share of the daily limit that raises the alert (CA-OBS-03.1).
const DefaultAlertThreshold = 0.8

// Alert is a consumption warning: the consumption of a UTC day reached the threshold of its
// daily limit. Its String is the text the status command shows.
type Alert struct {
	// Day is the UTC day, YYYY-MM-DD.
	Day string `json:"day"`
	// Used is the consumption of the day, in the unit of Limit.
	Used float64 `json:"used"`
	// Limit is the daily limit.
	Limit float64 `json:"limit"`
	// Threshold is the share of Limit that raises the alert, in (0, 1].
	Threshold float64 `json:"threshold"`
}

// String returns the warning shown by status and logged by Alerter.
func (a Alert) String() string {
	return fmt.Sprintf("daily consumption %s of %s reached %s%% of the limit on %s",
		formatAmount(a.Used), formatAmount(a.Limit), formatAmount(a.Used/a.Limit*100), a.Day)
}

func formatAmount(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 64)
}

// CheckDailyLimit returns the alert when used reaches threshold of limit. A limit of 0 or less
// means no limit and never alerts.
func CheckDailyLimit(day string, limit, used, threshold float64) (Alert, bool) {
	if limit <= 0 || used < limit*threshold {
		return Alert{}, false
	}
	return Alert{Day: day, Used: used, Limit: limit, Threshold: threshold}, true
}

// AlertOptions configures NewAlerter.
type AlertOptions struct {
	// DailyLimit is the daily consumption limit; 0 disables the alert.
	DailyLimit float64
	// Threshold is the share of the limit that raises the alert. Defaults to
	// DefaultAlertThreshold.
	Threshold float64
	// Clock tells the current UTC day. Defaults to SystemClock.
	Clock Clock
	// Logger receives the warning (CA-OBS-03.1). Defaults to a logger that discards.
	Logger *slog.Logger
}

// Alerter logs a warning the first time each UTC day the consumption reaches the threshold of
// the daily limit, and keeps the warnings so the status command can show them. It is safe for
// concurrent use.
type Alerter struct {
	limit     float64
	threshold float64
	clock     Clock
	logger    *slog.Logger

	mu       sync.Mutex
	warnings []Alert
}

// NewAlerter validates the options and builds an Alerter.
func NewAlerter(opts AlertOptions) (*Alerter, error) {
	if opts.Threshold == 0 {
		opts.Threshold = DefaultAlertThreshold
	}
	if opts.Threshold < 0 || opts.Threshold > 1 {
		return nil, fmt.Errorf("new alerter: %v: %w", opts.Threshold, ErrInvalidThreshold)
	}
	if opts.Clock == nil {
		opts.Clock = SystemClock{}
	}
	if opts.Logger == nil {
		opts.Logger = slog.New(slog.DiscardHandler)
	}
	return &Alerter{limit: opts.DailyLimit, threshold: opts.Threshold, clock: opts.Clock, logger: opts.Logger}, nil
}

// Check compares the consumption of the current UTC day with the limit. When it reaches the
// threshold for the first time that day it logs a warning and keeps it; the alert is returned
// whenever the threshold is reached.
func (a *Alerter) Check(ctx context.Context, used float64) (Alert, bool) {
	day := DayKey(a.clock.Now())
	alert, ok := CheckDailyLimit(day, a.limit, used, a.threshold)
	if !ok {
		return Alert{}, false
	}
	a.mu.Lock()
	first := len(a.warnings) == 0 || a.warnings[len(a.warnings)-1].Day != day
	if first {
		a.warnings = append(a.warnings, alert)
	}
	a.mu.Unlock()
	if first {
		a.logger.WarnContext(ctx, alert.String(),
			slog.String("event", "consumption_alert"), slog.String("day", day),
			slog.Float64("used", used), slog.Float64("limit", a.limit))
	}
	return alert, true
}

// Warnings returns the texts of the alerts raised, oldest first, for the status command.
func (a *Alerter) Warnings() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := make([]string, 0, len(a.warnings))
	for _, w := range a.warnings {
		out = append(out, w.String())
	}
	return out
}
