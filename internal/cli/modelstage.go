package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/camtordev/bunji/internal/analysis"
	"github.com/camtordev/bunji/internal/analysis/introspect"
	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/ingest"
	"github.com/camtordev/bunji/internal/model"
	"github.com/camtordev/bunji/internal/pipeline"
	"github.com/camtordev/bunji/internal/regen"
)

// modelStageName is the pipeline stage that builds and saves the system model.
const modelStageName = "model"

// modelStage reconciles the claims of the sources into the model and saves it as canonical JSON,
// with the evidence folder and its index next to it. The sources are the exploration and, when their stages
// ran, the static analysis and the introspection of the running system (HU-ANA-02).
type modelStage struct {
	// static adds the facts of analysis/facts.json.
	static bool
	// introspect adds introspect/facts.json and its evidence.
	introspect bool
	// regen reads regen/plan.json: a partial plan merges the screens that were not explored again from
	// regen/previous (HU-REG-02).
	regen bool
}

var _ pipeline.Stage = modelStage{}

func (modelStage) Name() string { return modelStageName }

func (s modelStage) Inputs() []pipeline.ArtifactRef {
	in := []pipeline.ArtifactRef{ingest.SourceArtifact(), explore.InputArtifact(), explore.EvidenceArtifact(),
		explore.IndexArtifact()}
	if s.static {
		in = append(in, analysis.FactsArtifact())
	}
	if s.introspect {
		in = append(in, introspect.FactsArtifact(), introspect.EvidenceArtifact())
	}
	if s.regen {
		in = append(in, regen.PlanArtifact(), regen.PreviousArtifact())
	}
	return in
}

func (modelStage) Outputs() []pipeline.ArtifactRef {
	return []pipeline.ArtifactRef{
		{Stage: modelStageName, Name: model.ManifestFileName, FormatVersion: 1},
		{Stage: modelStageName, Name: model.EvidenceDirName, FormatVersion: 1},
		{Stage: modelStageName, Name: model.EvidenceIndexFileName, FormatVersion: 1},
	}
}

// Run builds the model, saves it, copies the evidence and checks that every evidence resolves.
func (s modelStage) Run(ctx context.Context, env pipeline.StageEnv) error {
	in, err := s.input(env)
	if err != nil {
		return err
	}
	builder, err := model.NewBuilder()
	if err != nil {
		return err
	}
	m, err := builder.Build(ctx, in)
	if err != nil {
		return err
	}
	m, prev, err := s.merge(ctx, env, m)
	if err != nil {
		return err
	}
	store, err := model.NewStore()
	if err != nil {
		return err
	}
	if err := store.Save(ctx, env.Dir, m); err != nil {
		return err
	}
	evidence := filepath.Join(env.Dir, model.EvidenceDirName)
	if err := copyTree(env.InputPath(explore.EvidenceArtifact()), evidence); err != nil {
		return err
	}
	if s.introspect {
		if err := copyTree(env.InputPath(introspect.EvidenceArtifact()), evidence); err != nil {
			return err
		}
	}
	idx, err := model.ReadEvidenceIndex(ctx, filepath.Dir(env.InputPath(explore.IndexArtifact())))
	if err != nil {
		return err
	}
	if prev != nil {
		if err := reuseEvidence(ctx, prev.dir, evidence, idx); err != nil {
			return err
		}
	}
	if err := model.WriteEvidenceIndex(ctx, env.Dir, idx); err != nil {
		return err
	}
	env.Logger.InfoContext(ctx, "model saved", "screens", len(m.Screens), "states", len(m.States),
		"facts", len(m.Facts))
	return model.VerifyEvidence(ctx, m, model.Resources{SourceDir: env.InputPath(ingest.SourceArtifact()),
		EvidenceDir: evidence, Index: idx})
}

// input is the input of the exploration with the claims of the static analysis and the introspection.
func (s modelStage) input(env pipeline.StageEnv) (model.Input, error) {
	var in model.Input
	data, err := os.ReadFile(env.InputPath(explore.InputArtifact()))
	if err != nil {
		return in, fmt.Errorf("cli: read model input: %w", err)
	}
	if err := json.Unmarshal(data, &in); err != nil {
		return in, fmt.Errorf("cli: decode model input: %w", err)
	}
	var files []string
	if s.static {
		files = append(files, env.InputPath(analysis.FactsArtifact()))
	}
	if s.introspect {
		files = append(files, env.InputPath(introspect.FactsArtifact()))
	}
	var all []analysis.Fact
	for _, f := range files {
		facts, err := analysis.ReadFacts(f)
		if err != nil {
			return in, err
		}
		all = append(all, facts...)
		claims, skipped := analysis.ToModel(facts, &in.Entities)
		in.Claims = append(in.Claims, claims...)
		env.Logger.Info("facts added to the model", "file", filepath.Base(filepath.Dir(f))+"/"+filepath.Base(f),
			"claims", len(claims), "skipped", skipped)
	}
	// The forms of the code are joined once every route has its screen.
	rules := analysis.FieldClaims(all, &in.Entities, in.Claims)
	in.Claims = append(in.Claims, rules...)
	env.Logger.Info("rules of the code joined to the fields", "claims", len(rules))
	return in, nil
}

// copyTree copies the regular files of src into dst.
func copyTree(src, dst string) error {
	err := filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o750)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o600)
	})
	if err != nil {
		return fmt.Errorf("cli: copy evidence: %w", err)
	}
	return nil
}
