package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/camtordev/bunji/internal/ingest"
	"github.com/camtordev/bunji/internal/model"
	"github.com/camtordev/bunji/internal/pipeline"
	"github.com/camtordev/bunji/internal/regen"
)

// regenStage plans a regeneration (HU-REG-02): it lists the files changed since the previous analysis of the
// repository, copies its model to regen/previous and writes regen/plan.json with the screens to explore again.
type regenStage struct {
	// repo is the local repository; empty for a remote one, which always gets a full plan.
	repo string
	// sha is the commit of this analysis; dirty means the working tree has uncommitted changes.
	sha   string
	dirty bool
	// previous is the last earlier analysis of the repository with another key, and prevDir its model folder.
	previous *regen.Entry
	prevDir  string
	// force asks for a full regeneration (CA-REG-01.2).
	force bool
}

var _ pipeline.Stage = regenStage{}

func (regenStage) Name() string { return regen.StageName }

func (regenStage) Inputs() []pipeline.ArtifactRef {
	return []pipeline.ArtifactRef{ingest.SourceArtifact()}
}

func (regenStage) Outputs() []pipeline.ArtifactRef {
	return []pipeline.ArtifactRef{regen.PlanArtifact(), regen.PreviousArtifact()}
}

// Run writes the plan; any doubt about what changed gives a full plan, never a partial one.
func (s regenStage) Run(ctx context.Context, env pipeline.StageEnv) error {
	prevOut := filepath.Join(env.Dir, regen.PreviousDirName)
	if err := os.MkdirAll(prevOut, 0o750); err != nil {
		return fmt.Errorf("cli: regen: %w", err)
	}
	p, err := s.plan(ctx, env, prevOut)
	if err != nil {
		return err
	}
	if p.Full {
		// A full plan does not merge anything: previous/ stays empty.
		if err := os.RemoveAll(prevOut); err != nil {
			return fmt.Errorf("cli: regen: %w", err)
		}
		if err := os.MkdirAll(prevOut, 0o750); err != nil {
			return fmt.Errorf("cli: regen: %w", err)
		}
	}
	env.Logger.InfoContext(ctx, "regeneration planned", "full", p.Full, "reason", p.Reason,
		"changed", len(p.Changed), "affected", len(p.Affected))
	return regen.WritePlan(filepath.Join(env.Dir, regen.PlanFileName), p)
}

func (s regenStage) plan(ctx context.Context, env pipeline.StageEnv, prevOut string) (regen.Plan, error) {
	switch {
	case s.force:
		return regen.FullPlan(regen.ReasonForced), nil
	case s.previous == nil:
		return regen.FullPlan(regen.ReasonNoPrevious), nil
	}
	if _, err := os.Stat(filepath.Join(s.prevDir, model.ManifestFileName)); err != nil {
		return regen.FullPlan(regen.ReasonNoPrevious), nil
	}
	if s.repo == "" {
		return withPrevious(regen.FullPlan(regen.ReasonNoDiff), s.previous), nil
	}
	to := s.sha
	if s.dirty {
		to = ""
	}
	changed, err := regen.Changed(ctx, s.repo, s.previous.SHA, to)
	if err != nil {
		env.Logger.WarnContext(ctx, "changed files not listed", "error", err)
		return withPrevious(regen.FullPlan(regen.ReasonNoDiff), s.previous), nil
	}
	if err := copyTree(s.prevDir, prevOut); err != nil {
		return regen.Plan{}, err
	}
	store, err := model.NewStore()
	if err != nil {
		return regen.Plan{}, err
	}
	prev, err := store.Load(ctx, prevOut)
	if err != nil {
		env.Logger.WarnContext(ctx, "previous model not loaded", "error", err)
		return withPrevious(regen.FullPlan(regen.ReasonNoPrevious), s.previous), nil
	}
	return withPrevious(regen.Affect(changed, prev), s.previous), nil
}

func withPrevious(p regen.Plan, e *regen.Entry) regen.Plan {
	p.Previous = e.Key
	return p
}

// readPlan reads plan.json; a missing plan means a full run.
func readPlan(file string) (regen.Plan, error) {
	p, err := regen.ReadPlan(file)
	if errors.Is(err, os.ErrNotExist) {
		return regen.FullPlan(regen.ReasonNoPrevious), nil
	}
	return p, err
}
