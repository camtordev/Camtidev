package pipeline

import "time"

// StatusFormatVersion is the format version of run.json.
const StatusFormatVersion = 1

// StageState is the lifecycle state of a stage (CA-ORQ-01.1).
type StageState string

// Stage states.
const (
	StatePending   StageState = "pending"
	StateRunning   StageState = "running"
	StateCompleted StageState = "completed"
	StateFailed    StageState = "failed"
)

// StageStatus is the state of one stage in a run.
type StageStatus struct {
	Name       string     `json:"name"`
	State      StageState `json:"state"`
	StartedAt  *time.Time `json:"startedAt,omitempty"`
	FinishedAt *time.Time `json:"finishedAt,omitempty"`
	DurationMs int64      `json:"durationMs"`
	// Reason explains a failure (CA-ORQ-01.2).
	Reason string `json:"reason,omitempty"`
	// LogPath is where the stage logs are (CA-ORQ-01.2).
	LogPath string `json:"logPath,omitempty"`
}

// RunStatus is the content of run.json, kept outside the canonical artifacts because it has timestamps.
type RunStatus struct {
	FormatVersion int           `json:"formatVersion"`
	RunID         string        `json:"runId"`
	AnalysisKey   string        `json:"analysisKey"`
	StartedAt     time.Time     `json:"startedAt"`
	FinishedAt    *time.Time    `json:"finishedAt,omitempty"`
	Stages        []StageStatus `json:"stages"`
	// Warnings holds run-level warnings, such as consumption alerts (CA-OBS-03.1).
	Warnings []string `json:"warnings,omitempty"`
}

// EventKind classifies orchestrator events.
type EventKind string

// Event kinds.
const (
	EventStageStarted  EventKind = "stage_started"
	EventStageFinished EventKind = "stage_finished"
	EventStageFailed   EventKind = "stage_failed"
	EventStageSkipped  EventKind = "stage_skipped"
)

// Event is emitted by the orchestrator so the CLI can show progress (CA-CLI-05.4).
type Event struct {
	Kind  EventKind `json:"kind"`
	Stage string    `json:"stage"`
	Time  time.Time `json:"time"`
	Err   string    `json:"error,omitempty"`
}
