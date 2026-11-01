package telemetry

import "time"

// UsageRecord is one LLM call (CA-OBS-01.1, CA-OBS-01.2).
type UsageRecord struct {
	Time         time.Time `json:"time"`
	Stage        string    `json:"stage,omitempty"`
	Session      string    `json:"session,omitempty"`
	Provider     string    `json:"provider"`
	Model        string    `json:"model"`
	InputTokens  int64     `json:"inputTokens"`
	OutputTokens int64     `json:"outputTokens"`
	// CostUSD is the estimated cost from configured prices; 0 when no price is known (CA-OBS-01.3).
	CostUSD float64 `json:"costUsd"`
}

// Totals aggregates usage.
type Totals struct {
	Calls        int64   `json:"calls"`
	InputTokens  int64   `json:"inputTokens"`
	OutputTokens int64   `json:"outputTokens"`
	CostUSD      float64 `json:"costUsd"`
}

// CostReport is the output of the cost command (CA-OBS-02.1, CA-OBS-02.2).
type CostReport struct {
	FormatVersion int               `json:"formatVersion"`
	Total         Totals            `json:"total"`
	ByStage       map[string]Totals `json:"byStage"`
	BySession     map[string]Totals `json:"bySession"`
	// ByDay is keyed by UTC date, YYYY-MM-DD.
	ByDay map[string]Totals `json:"byDay"`
}
