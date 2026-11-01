package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/camtordev/camtidev/internal/pipeline"
)

// statusCommand shows the status of the last run, as text or as JSON (status.schema.json).
func (a *App) statusCommand(lang string) *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "status",
		Short: a.tr.T(lang, keyCmdPrefix+"status"+keyShortSuffix),
		Args:  noArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			run, err := a.loadStatus(cmd.Context())
			if err != nil {
				return err
			}
			if asJSON {
				if run.Stages == nil {
					run.Stages = []pipeline.StageStatus{}
				}
				return writeJSON(cmd.OutOrStdout(), run)
			}
			return a.printStatus(cmd.OutOrStdout(), lang, run)
		},
	}
	cmd.Flags().BoolVar(&asJSON, jsonFlag, false, a.tr.T(lang, keyFlagJSON))
	return cmd
}

// loadStatus reads the run status from the injected source.
func (a *App) loadStatus(ctx context.Context) (pipeline.RunStatus, error) {
	if a.deps.Status == nil {
		return pipeline.RunStatus{}, &UserError{Key: keyNoRun, Err: ErrNoData}
	}
	run, err := a.deps.Status.Status(ctx)
	if errors.Is(err, ErrNoData) {
		return pipeline.RunStatus{}, &UserError{Key: keyNoRun, Err: err}
	}
	if err != nil {
		return pipeline.RunStatus{}, fmt.Errorf("cli: read run status: %w", err)
	}
	return run, nil
}

// printStatus writes the run status as translated text.
func (a *App) printStatus(w io.Writer, lang string, run pipeline.RunStatus) error {
	var out lines
	out.add("%s", a.tr.T(lang, keyStatusHeader, run.RunID, run.AnalysisKey))
	out.add("%s", a.tr.T(lang, keyStatusStarted, run.StartedAt.UTC().Format(time.RFC3339)))
	if run.FinishedAt != nil {
		out.add("%s", a.tr.T(lang, keyStatusFinished, run.FinishedAt.UTC().Format(time.RFC3339)))
	}
	width := 0
	for _, stage := range run.Stages {
		width = max(width, len(stage.Name))
	}
	for _, stage := range run.Stages {
		out.add("  %-*s  %s", width, stage.Name, a.stageDetail(lang, stage))
	}
	for _, warning := range run.Warnings {
		out.add("%s", a.tr.T(lang, keyStatusWarning, warning))
	}
	return out.flush(w)
}

// stageDetail returns the translated state, duration, reason and log of a stage.
func (a *App) stageDetail(lang string, stage pipeline.StageStatus) string {
	parts := []string{a.stateName(lang, stage.State)}
	if stage.State == pipeline.StateCompleted || stage.State == pipeline.StateFailed {
		parts = append(parts, fmt.Sprintf("%d ms", stage.DurationMs))
	}
	if stage.Reason != "" {
		parts = append(parts, a.tr.T(lang, keyStatusReason, stage.Reason))
	}
	if stage.LogPath != "" {
		parts = append(parts, a.tr.T(lang, keyStatusLog, stage.LogPath))
	}
	return strings.Join(parts, " · ")
}

// stateName translates a stage state; an unknown state is shown as is.
func (a *App) stateName(lang string, state pipeline.StageState) string {
	key := keyStatePrefix + string(state)
	if name := a.tr.T(lang, key); name != key {
		return name
	}
	return string(state)
}
