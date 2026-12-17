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

// Run copies the previous model, for the merge and the report of changes, and writes the plan. Any doubt
// about what changed gives a full plan, never a partial one.
func (s regenStage) Run(ctx context.Context, env pipeline.StageEnv) error {
	prevOut := filepath.Join(env.Dir, regen.PreviousDirName)
	if err := os.MkdirAll(prevOut, 0o750); err != nil {
		return fmt.Errorf("cli: regen: %w", err)
	}
	prev, err := s.copyPrevious(ctx, env, prevOut)
	if err != nil {
		return err
	}
	p := s.plan(ctx, env, prev)
	env.Logger.InfoContext(ctx, "regeneration planned", "full", p.Full, "reason", p.Reason,
		"changed", len(p.Changed), "affected", len(p.Affected))
	return regen.WritePlan(filepath.Join(env.Dir, regen.PlanFileName), p)
}

// copyPrevious copies the model of the previous analysis to prevOut and loads it; nil when there is none or
// it cannot be read, and then prevOut stays empty.
func (s regenStage) copyPrevious(ctx context.Context, env pipeline.StageEnv, prevOut string) (*model.Model, error) {
	if s.previous == nil {
		return nil, nil
	}
	if _, err := os.Stat(filepath.Join(s.prevDir, model.ManifestFileName)); err != nil {
		return nil, nil
	}
	if err := copyTree(s.prevDir, prevOut); err != nil {
		return nil, err
	}
	store, err := model.NewStore()
	if err != nil {
		return nil, err
	}
	prev, err := store.Load(ctx, prevOut)
	if err == nil {
		return prev, nil
	}
	env.Logger.WarnContext(ctx, "previous model not loaded", "error", err)
	if err := os.RemoveAll(prevOut); err != nil {
		return nil, fmt.Errorf("cli: regen: %w", err)
	}
	if err := os.MkdirAll(prevOut, 0o750); err != nil {
		return nil, fmt.Errorf("cli: regen: %w", err)
	}
	return nil, nil
}

func (s regenStage) plan(ctx context.Context, env pipeline.StageEnv, prev *model.Model) regen.Plan {
	switch {
	case s.force:
		return withPrevious(regen.FullPlan(regen.ReasonForced), s.previous, prev)
	case prev == nil:
		return regen.FullPlan(regen.ReasonNoPrevious)
	case s.repo == "":
		return withPrevious(regen.FullPlan(regen.ReasonNoDiff), s.previous, prev)
	}
	to := s.sha
	if s.dirty {
		to = ""
	}
	changed, err := regen.Changed(ctx, s.repo, s.previous.SHA, to)
	if err != nil {
		env.Logger.WarnContext(ctx, "changed files not listed", "error", err)
		return withPrevious(regen.FullPlan(regen.ReasonNoDiff), s.previous, prev)
	}
	return withPrevious(regen.Affect(changed, prev), s.previous, prev)
}

// withPrevious names the previous analysis in the plan when its model was copied.
func withPrevious(p regen.Plan, e *regen.Entry, prev *model.Model) regen.Plan {
	if e != nil && prev != nil {
		p.Previous = e.Key
	}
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
