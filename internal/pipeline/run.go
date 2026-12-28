package pipeline

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
)

// Run executes the stages in order and returns the final RunStatus, also persisted in run.json.
//
// A stage whose manifest is still valid for its current inputs is skipped (EventStageSkipped). Any other
// stage starts from an empty directory. Run stops at the first stage that cannot start (ErrMissingInput),
// fails (ErrStageFailed) or does not write a declared output (ErrMissingOutput); later stages stay pending.
// Calling Run again on the same workspace resumes the pipeline (HU-ORQ-03).
func (o *Orchestrator) Run(ctx context.Context) (RunStatus, error) {
	t := newTracker(ctx, o)
	if err := t.persist(); err != nil {
		return t.status, err
	}
	for i, s := range o.stages {
		if err := o.runStage(ctx, t, i, s); err != nil {
			return t.done(err)
		}
	}
	return t.done(nil)
}

func (o *Orchestrator) runStage(ctx context.Context, t *tracker, i int, s Stage) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("pipeline: stage %q not started: %w", s.Name(), err)
	}
	inputs, err := o.ws.resolveInputs(ctx, s.Inputs())
	if err != nil {
		err = fmt.Errorf("stage %q not started: %w", s.Name(), err)
		return errors.Join(err, t.failed(i, err))
	}
	if r, ok := s.(Refresher); (!ok || !r.Refresh()) && o.ws.isComplete(ctx, s, inputs) {
		o.logger.InfoContext(ctx, "stage skipped: valid artifacts found", "stage", s.Name())
		if _, ok := s.(Reviver); ok {
			t.revivable = append(t.revivable, i)
		}
		return t.skipped(i)
	}
	if !standalone(s) {
		if err := o.reviveSkipped(ctx, t); err != nil {
			return err
		}
		// A revival may rewrite what it produced (the execution writes system.json with the new port): the stage
		// reads, and records, the artifacts as they are now.
		if inputs, err = o.ws.resolveInputs(ctx, s.Inputs()); err != nil {
			err = fmt.Errorf("stage %q not started: %w", s.Name(), err)
			return errors.Join(err, t.failed(i, err))
		}
	}
	if err := t.started(i); err != nil {
		return err
	}
	if err := o.executeRebuilding(ctx, t, i, inputs); err != nil {
		return errors.Join(err, t.failed(i, err))
	}
	return t.finished(i)
}

// executeRebuilding executes stage i, again each time that it asks for the running system to be built again.
func (o *Orchestrator) executeRebuilding(ctx context.Context, t *tracker, i int, inputs []ArtifactRecord) error {
	s := o.stages[i]
	for {
		err := o.execute(ctx, s, inputs)
		if !errors.Is(err, ErrRebuild) || !o.rebuild(t, i) {
			return err
		}
		if err := o.reviveSkipped(ctx, t); err != nil {
			return err
		}
		if inputs, err = o.ws.resolveInputs(ctx, s.Inputs()); err != nil {
			return fmt.Errorf("stage %q not started again: %w", s.Name(), err)
		}
	}
}

// standalone reports whether s runs without the effect of the reused stages.
func standalone(s Stage) bool {
	st, ok := s.(Standalone)
	return ok && st.Standalone()
}

// execute runs a stage from a clean directory and, on success, writes its manifest last so that a directory
// without a valid manifest always means an interrupted stage (CA-ORQ-03.2).
func (o *Orchestrator) execute(ctx context.Context, s Stage, inputs []ArtifactRecord) error {
	name := s.Name()
	dir := o.ws.StageDir(name)
	if err := resetDir(dir); err != nil {
		return err
	}
	logFile, err := openLog(o.ws.LogPath(name))
	if err != nil {
		return err
	}
	defer func() { _ = logFile.Close() }()
	logger := slog.New(slog.NewMultiHandler(o.logger.Handler(), o.logHandler(logFile))).With("stage", name)
	logger.InfoContext(ctx, "stage started")
	if err := s.Run(ctx, StageEnv{Dir: dir, Logger: logger, Workspace: o.ws}); err != nil {
		if errors.Is(err, ErrRebuild) {
			logger.InfoContext(ctx, "the running system is built again", "asked by", name)
		} else {
			logger.ErrorContext(ctx, "stage failed", "error", err.Error())
		}
		return fmt.Errorf("%w: %q: %w", ErrStageFailed, name, err)
	}
	if inputs, err = o.keepAmended(ctx, s, inputs); err != nil {
		return err
	}
	outputs, err := o.ws.hashOutputs(ctx, s.Outputs())
	if err != nil {
		logger.ErrorContext(ctx, "stage output missing", "error", err.Error())
		return fmt.Errorf("stage %q: %w", name, err)
	}
	m := Manifest{FormatVersion: ManifestFormatVersion, Stage: name, Inputs: inputs, Outputs: outputs}
	if err := o.ws.writeManifest(m); err != nil {
		return err
	}
	logger.InfoContext(ctx, "stage completed", "outputs", len(outputs))
	return nil
}

// resetDir leaves dir empty, removing whatever an interrupted attempt left behind.
func resetDir(dir string) error {
	if err := os.RemoveAll(dir); err != nil {
		return fmt.Errorf("pipeline: clean %s: %w", dir, err)
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return fmt.Errorf("pipeline: create %s: %w", dir, err)
	}
	return nil
}

// openLog creates or truncates the log file of a stage attempt.
func openLog(path string) (*os.File, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return nil, fmt.Errorf("pipeline: create log dir: %w", err)
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, fmt.Errorf("pipeline: open log %s: %w", path, err)
	}
	return f, nil
}

// reviveSkipped revives the reused stages that need it. A stage that cannot be revived runs again, so the
// stages after it always find the effect they depend on.
func (o *Orchestrator) reviveSkipped(ctx context.Context, t *tracker) error {
	pending := t.revivable
	t.revivable = nil
	for _, i := range pending {
		s := o.stages[i]
		env := StageEnv{Dir: o.ws.StageDir(s.Name()), Logger: o.logger.With("stage", s.Name()), Workspace: o.ws}
		err := s.(Reviver).Revive(ctx, env)
		if err == nil {
			err = o.ws.refreshOutputs(ctx, s)
		}
		if err == nil {
			continue
		}
		o.logger.WarnContext(ctx, "stage cannot be revived; running it again", "stage", s.Name(), "error", err.Error())
		inputs, rerr := o.ws.resolveInputs(ctx, s.Inputs())
		if rerr == nil {
			rerr = o.execute(ctx, s, inputs)
		}
		if rerr != nil {
			return errors.Join(rerr, t.failed(i, rerr))
		}
	}
	return nil
}
