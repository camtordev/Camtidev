package cascade

import (
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
)

// RepairLogFile is the file of the repair log, in the work directory of the run (CA-EJE-03.4).
const RepairLogFile = "repair-log.jsonl"

// Rejection is an operation of the agent that was not applied, and why.
type Rejection struct {
	Op     string `json:"op"`
	Reason string `json:"reason"`
}

// Who decided a repair that Bunji prepared (RepairEntry.DecidedBy).
const (
	// DecidedByBunji is a candidate that Bunji tried by itself: the only one, or the next one without a model.
	DecidedByBunji = "bunji"
	// DecidedByModel is a candidate that the model chose among several.
	DecidedByModel = "model"
)

// RepairEntry is one iteration of the repair agent: the error it saw and what it changed. A repair that Bunji
// prepared names its candidate, the candidates that were offered and who decided.
type RepairEntry struct {
	Iteration  int         `json:"iteration"`
	Stage      string      `json:"stage"`
	Component  string      `json:"component"`
	Error      string      `json:"error"`
	Operations []RepairOp  `json:"operations"`
	Rejected   []Rejection `json:"rejected"`
	Candidate  string      `json:"candidate,omitempty"`
	Offered    []string    `json:"offered,omitempty"`
	DecidedBy  string      `json:"decidedBy,omitempty"`
}

// repairLog is the log of the repairs of a run, shared by the repair agent and the Guide.
type repairLog struct {
	mu      sync.Mutex
	entries []RepairEntry
}

func (l *repairLog) all() []RepairEntry {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]RepairEntry(nil), l.entries...)
}

// next returns the number of the next iteration.
func (l *repairLog) next() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.entries) + 1
}

// add keeps the entry and appends it to the log file of the work directory.
func (l *repairLog) add(ctx context.Context, logger *slog.Logger, e RepairEntry, workDir string) {
	if e.Operations == nil {
		e.Operations = []RepairOp{}
	}
	if e.Rejected == nil {
		e.Rejected = []Rejection{}
	}
	l.mu.Lock()
	l.entries = append(l.entries, e)
	l.mu.Unlock()
	logger.InfoContext(ctx, "repair iteration", "iteration", e.Iteration, "applied", len(e.Operations),
		"rejected", len(e.Rejected), "candidate", e.Candidate, "decidedBy", e.DecidedBy)
	if workDir == "" {
		return
	}
	if err := appendLog(filepath.Join(workDir, RepairLogFile), e); err != nil {
		logger.WarnContext(ctx, "cannot write the repair log", "error", err)
	}
}

func appendLog(path string, e RepairEntry) error {
	line, err := json.Marshal(e)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, werr := f.Write(append(line, '\n'))
	if cerr := f.Close(); werr == nil {
		werr = cerr
	}
	return werr
}
