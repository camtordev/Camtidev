package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/camtordev/camtidev/internal/explore"
	"github.com/camtordev/camtidev/internal/ingest"
	"github.com/camtordev/camtidev/internal/model"
	"github.com/camtordev/camtidev/internal/pipeline"
)

// modelStageName is the pipeline stage that builds and saves the system model.
const modelStageName = "model"

// modelStage reconciles the claims of the sources into the model and saves it as canonical JSON,
// with the evidence folder and its index next to it. In the reduced MVP the only source is the
// exploration.
type modelStage struct{}

var _ pipeline.Stage = modelStage{}

func (modelStage) Name() string { return modelStageName }

func (modelStage) Inputs() []pipeline.ArtifactRef {
	return []pipeline.ArtifactRef{ingest.SourceArtifact(), explore.InputArtifact(), explore.EvidenceArtifact(),
		explore.IndexArtifact()}
}

func (modelStage) Outputs() []pipeline.ArtifactRef {
	return []pipeline.ArtifactRef{
		{Stage: modelStageName, Name: model.ManifestFileName, FormatVersion: 1},
		{Stage: modelStageName, Name: model.EvidenceDirName, FormatVersion: 1},
		{Stage: modelStageName, Name: model.EvidenceIndexFileName, FormatVersion: 1},
	}
}

// Run builds the model, saves it, copies the evidence and checks that every evidence resolves.
func (modelStage) Run(ctx context.Context, env pipeline.StageEnv) error {
	data, err := os.ReadFile(env.InputPath(explore.InputArtifact()))
	if err != nil {
		return fmt.Errorf("cli: read model input: %w", err)
	}
	var in model.Input
	if err := json.Unmarshal(data, &in); err != nil {
		return fmt.Errorf("cli: decode model input: %w", err)
	}
	builder, err := model.NewBuilder()
	if err != nil {
		return err
	}
	m, err := builder.Build(ctx, in)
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
	idx, err := model.ReadEvidenceIndex(ctx, filepath.Dir(env.InputPath(explore.IndexArtifact())))
	if err != nil {
		return err
	}
	if err := model.WriteEvidenceIndex(ctx, env.Dir, idx); err != nil {
		return err
	}
	env.Logger.InfoContext(ctx, "model saved", "screens", len(m.Screens), "states", len(m.States),
		"facts", len(m.Facts))
	return model.VerifyEvidence(ctx, m, model.Resources{SourceDir: env.InputPath(ingest.SourceArtifact()),
		EvidenceDir: evidence, Index: idx})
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
