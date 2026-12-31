package cli

import (
	"cmp"
	"errors"
	"fmt"
	"path/filepath"

	"github.com/camtordev/bunji/internal/execution"
	"github.com/camtordev/bunji/internal/regen"
	"github.com/camtordev/bunji/internal/seed"
)

// Values of the status field of the generate --json output.
const (
	statusOK          = "ok"
	statusNeedsAnswer = "needs_answer"
	statusFailed      = "failed"
)

// generateJSON is the output of generate --json.
type generateJSON struct {
	Status       string               `json:"status"`
	Key          string               `json:"key,omitempty"`
	SHA          string               `json:"sha,omitempty"`
	Reproducible bool                 `json:"reproducible"`
	Workspace    string               `json:"workspace,omitempty"`
	Error        string               `json:"error,omitempty"`
	Questions    []execution.Question `json:"questions,omitempty"`
	Logs         string               `json:"logs,omitempty"`
	// Changes are the changes since the previous analysis (HU-REG-04).
	Changes *regen.Changes `json:"changes,omitempty"`
	// ReadOnly says that the run only read the code, because there is no API key.
	ReadOnly bool `json:"read_only,omitempty"`
	// CodeBrain is the path of the brain that the code alone gives; a failed run also has it.
	CodeBrain string `json:"code_brain,omitempty"`
	// CodeBrainHTML is the path of its page (--html).
	CodeBrainHTML string `json:"code_brain_html,omitempty"`
	// Brain is the path of the .bto brain of the published model.
	Brain string `json:"brain,omitempty"`
	// BrainHTML is the path of the HTML page of the brain (--html).
	BrainHTML string `json:"brain_html,omitempty"`
}

// generateReport describes the result of generate for --json.
func generateReport(res GenerateResult, readOnly bool, err error) generateJSON {
	out := generateJSON{Status: statusOK, Key: res.Identity.Key, SHA: res.Identity.SHA,
		Reproducible: res.Identity.Reproducible, Workspace: res.Workspace, Changes: res.Changes, Brain: res.Brain,
		BrainHTML: res.BrainHTML, CodeBrain: res.CodeBrain, CodeBrainHTML: res.CodeBrainHTML, ReadOnly: readOnly}
	if err == nil {
		return out
	}
	out.Status, out.Error = statusFailed, err.Error()
	var qe *execution.QuestionError
	if errors.As(err, &qe) {
		out.Status = statusNeedsAnswer
		out.Questions = []execution.Question{qe.Question}
	}
	if res.Workspace != "" && errors.Is(err, execution.ErrNotStarted) {
		out.Logs = logsDir(res.Workspace)
	}
	return out
}

func logsDir(workspace string) string {
	return filepath.Join(workspace, execution.StageName, "logs")
}

// targetError classifies the failures of the analyzed system as ErrTargetSystem (exit code 2): an
// unanswered question, a system that did not start or a failed seeder. A failure of the machine gets its own message
// and exit code 1. It returns nil for others.
func targetError(workspace string, err error) error {
	var qe *execution.QuestionError
	var me *execution.MachineError
	switch {
	case errors.As(err, &me):
		// E-98: not the fault of the project, so it is no failure of the target system.
		return &UserError{Key: keyMachinePrefix + me.Kind, Args: []any{me.Line}, Err: err}
	case errors.As(err, &qe):
		q := qe.Question
		args := []any{q.ID, q.Error, cmp.Or(q.Component, q.ID), logsDir(workspace)}
		return &UserError{Key: keyNeedsAnswer, Args: args,
			Err: fmt.Errorf("%w: %w", ErrTargetSystem, err)}
	case errors.Is(err, execution.ErrNotStarted):
		key := keyNotStarted
		if errors.Is(err, execution.ErrPython2) {
			key = keyPython2
		}
		return &UserError{Key: key, Args: []any{logsDir(workspace)},
			Err: fmt.Errorf("%w: %w", ErrTargetSystem, err)}
	case errors.Is(err, seed.ErrSeedFailed), errors.Is(err, seed.ErrUserFailed):
		return &UserError{Key: keySeedFailed, Args: []any{err.Error()}, Err: fmt.Errorf("%w: %w", ErrTargetSystem, err)}
	case errors.Is(err, execution.ErrInvalidRecipe):
		return usageError(keyRecipeInvalid, err, err.Error())
	default:
		return nil
	}
}
