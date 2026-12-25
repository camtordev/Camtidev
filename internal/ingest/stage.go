package ingest

import (
	"context"
	"encoding/json"
	"fmt"
	"os"

	"github.com/camtordev/bunji/internal/pipeline"
)

// Names of the stage and its artifacts in the workspace.
const (
	// StageName is the pipeline stage that materializes the source.
	StageName = "ingest"
	// SourceDirName is the artifact with the isolated copy.
	SourceDirName = "src"
	// IdentityFileName is the artifact with the Identity as JSON.
	IdentityFileName = "source.json"
)

// SourceArtifact is the isolated copy produced by the ingest stage.
func SourceArtifact() pipeline.ArtifactRef {
	return pipeline.ArtifactRef{Stage: StageName, Name: SourceDirName, FormatVersion: 1}
}

// IdentityArtifact is source.json, the identity of the analysis, produced by the ingest stage.
func IdentityArtifact() pipeline.ArtifactRef {
	return pipeline.ArtifactRef{Stage: StageName, Name: IdentityFileName, FormatVersion: IdentityFormatVersion}
}

// Stage is the pipeline stage that materializes a source whose identity was computed beforehand,
// since the identity names the workspace.
type Stage struct {
	ing  Ingestor
	src  Source
	want Identity
}

var _ pipeline.Stage = (*Stage)(nil)

// NewStage returns the ingest stage for src, expected to have the identity want.
func NewStage(ing Ingestor, src Source, want Identity) *Stage {
	return &Stage{ing: ing, src: src, want: want}
}

// Name returns StageName.
func (s *Stage) Name() string { return StageName }

// Inputs returns nil: the stage reads the repository, not artifacts.
func (s *Stage) Inputs() []pipeline.ArtifactRef { return nil }

// Outputs returns the copy and source.json.
func (s *Stage) Outputs() []pipeline.ArtifactRef {
	return []pipeline.ArtifactRef{SourceArtifact(), IdentityArtifact()}
}

// Run materializes the source in the stage directory and writes source.json. It fails with ErrChanged
// when the source no longer has the expected identity.
func (s *Stage) Run(ctx context.Context, env pipeline.StageEnv) error {
	id, err := s.ing.Materialize(ctx, s.src, env.OutputPath(SourceDirName))
	if err != nil {
		return err
	}
	if id.Key != s.want.Key {
		return fmt.Errorf("%w: analysis key %s, expected %s", ErrChanged, id.Key, s.want.Key)
	}
	made, err := completeConfigs(env.OutputPath(SourceDirName))
	if err != nil {
		return err
	}
	if len(made) > 0 {
		env.Logger.InfoContext(ctx, "configuration completed from its examples", "files", made)
	}
	manage, err := completeDjango(env.OutputPath(SourceDirName))
	if err != nil {
		return err
	}
	if manage != "" {
		env.Logger.InfoContext(ctx, "the project has no manage.py, using the one of Django", "file", manage)
	}
	data, err := json.MarshalIndent(id, "", "  ")
	if err != nil {
		return fmt.Errorf("ingest: encode identity: %w", err)
	}
	if err := os.WriteFile(env.OutputPath(IdentityFileName), append(data, '\n'), 0o600); err != nil {
		return fmt.Errorf("ingest: write identity: %w", err)
	}
	env.Logger.InfoContext(ctx, "source materialized", "mode", string(id.Mode), "sha", id.SHA,
		"reproducible", id.Reproducible)
	return nil
}
