package cascade

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
)

// RepairLogFile is the file of the repair log, in the work directory of the run (CA-EJE-03.4).
const RepairLogFile = "repair-log.jsonl"

// Rejection is an operation of the agent that was not applied, and why.
type Rejection struct {
	Op     string `json:"op"`
	Reason string `json:"reason"`
}

// RepairEntry is one iteration of the repair agent: the error it saw and what it changed.
type RepairEntry struct {
	Iteration  int         `json:"iteration"`
	Stage      string      `json:"stage"`
	Component  string      `json:"component"`
	Error      string      `json:"error"`
	Operations []RepairOp  `json:"operations"`
	Rejected   []Rejection `json:"rejected"`
}

// record keeps the entry and appends it to the log file of the work directory.
func (r *LLMRepairer) record(ctx context.Context, e RepairEntry, workDir string) {
	if e.Operations == nil {
		e.Operations = []RepairOp{}
	}
	if e.Rejected == nil {
		e.Rejected = []Rejection{}
	}
	r.mu.Lock()
	r.entries = append(r.entries, e)
	r.mu.Unlock()
	r.logger.InfoContext(ctx, "repair iteration", "iteration", e.Iteration, "applied", len(e.Operations),
		"rejected", len(e.Rejected))
	if workDir == "" {
		return
	}
	if err := appendLog(filepath.Join(workDir, RepairLogFile), e); err != nil {
		r.logger.WarnContext(ctx, "cannot write the repair log", "error", err)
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
