package cli

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/camtordev/bunji/internal/model"
	"github.com/camtordev/bunji/internal/pipeline"
	"github.com/camtordev/bunji/internal/regen"
)

// previousModel is the model of the previous analysis that a partial regeneration merges.
type previousModel struct {
	plan  regen.Plan
	model *model.Model
	// dir is regen/previous, with the evidence folder and its index.
	dir string
}

// previous loads the previous model when the plan is partial; nil means the model is built from scratch.
func (s modelStage) previous(ctx context.Context, env pipeline.StageEnv) (*previousModel, error) {
	if !s.regen {
		return nil, nil
	}
	p, err := readPlan(env.InputPath(regen.PlanArtifact()))
	if err != nil {
		return nil, err
	}
	if p.Full {
		return nil, nil
	}
	dir := env.InputPath(regen.PreviousArtifact())
	store, err := model.NewStore()
	if err != nil {
		return nil, err
	}
	m, err := store.Load(ctx, dir)
	if err != nil {
		return nil, fmt.Errorf("cli: load previous model: %w", err)
	}
	return &previousModel{plan: p, model: m, dir: dir}, nil
}

// merge adds the previous model to m when the plan is partial; prev is nil otherwise.
func (s modelStage) merge(ctx context.Context, env pipeline.StageEnv, m *model.Model) (
	*model.Model, *previousModel, error) {
	prev, err := s.previous(ctx, env)
	if err != nil || prev == nil {
		return m, nil, err
	}
	merged, reused := regen.Merge(prev.model, m, prev.plan.Affected)
	if err := model.CheckIntegrity(merged); err != nil {
		return nil, nil, fmt.Errorf("cli: merge previous model: %w", err)
	}
	env.Logger.InfoContext(ctx, "previous model reused", "previous", prev.plan.Previous,
		"screens", len(reused.Screens), "states", len(reused.States))
	return merged, prev, nil
}

// reuseEvidence copies the evidence of the previous model that the new exploration did not produce again,
// and the hashes of its screenshots, so the copied states keep their screenshots.
func reuseEvidence(ctx context.Context, prevDir, evidence string, idx model.EvidenceIndex) error {
	src := filepath.Join(prevDir, model.EvidenceDirName)
	err := filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(evidence, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o750)
		}
		if _, err := os.Stat(target); err == nil {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o600)
	})
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("cli: reuse previous evidence: %w", err)
	}
	prevIdx, err := model.ReadEvidenceIndex(ctx, prevDir)
	if err != nil {
		return err
	}
	for id, hash := range prevIdx.Screenshots {
		if _, ok := idx.Screenshots[id]; !ok {
			idx.Screenshots[id] = hash
		}
	}
	return nil
}
