package analysis

import (
	"context"
	"encoding/json"
	"fmt"
	"os"

	"github.com/camtordev/bunji/internal/ingest"
	"github.com/camtordev/bunji/internal/pipeline"
)

// Names of the stage and its artifacts in the workspace.
const (
	// StageName is the pipeline stage that analyzes the copy of the source.
	StageName = "analysis"
	// StackFileName is the artifact with the StackReport as JSON.
	StackFileName = "stack.json"
)

// StackArtifact is stack.json, the stack of the project, produced by the analysis stage.
func StackArtifact() pipeline.ArtifactRef {
	return pipeline.ArtifactRef{Stage: StageName, Name: StackFileName, FormatVersion: 1}
}

// Stage is the pipeline stage that analyzes the isolated copy (HU-ANA-01).
type Stage struct {
	detector Detector
}

var _ pipeline.Stage = (*Stage)(nil)

// NewStage returns the analysis stage backed by detector.
func NewStage(detector Detector) *Stage { return &Stage{detector: detector} }

// Name returns StageName.
func (s *Stage) Name() string { return StageName }

// Inputs returns the isolated copy of the source.
func (s *Stage) Inputs() []pipeline.ArtifactRef {
	return []pipeline.ArtifactRef{ingest.SourceArtifact()}
}

// Outputs returns stack.json.
func (s *Stage) Outputs() []pipeline.ArtifactRef { return []pipeline.ArtifactRef{StackArtifact()} }

// Run detects the stack of the copy and writes stack.json. The analysis never writes to the copy.
func (s *Stage) Run(ctx context.Context, env pipeline.StageEnv) error {
	rep, err := s.detector.DetectStack(ctx, env.InputPath(ingest.SourceArtifact()))
	if err != nil {
		return fmt.Errorf("analysis: %w", err)
	}
	if err := WriteStack(env.OutputPath(StackFileName), rep); err != nil {
		return err
	}
	env.Logger.InfoContext(ctx, "stack detected", "components", len(rep.Components), "databases", len(rep.Databases),
		"unknown", len(rep.Unknown))
	return nil
}

// WriteStack writes the report as indented JSON.
func WriteStack(path string, rep StackReport) error {
	data, err := json.MarshalIndent(rep, "", "  ")
	if err != nil {
		return fmt.Errorf("analysis: encode stack: %w", err)
	}
	if err := os.WriteFile(path, append(data, '\n'), 0o600); err != nil {
		return fmt.Errorf("analysis: write stack: %w", err)
	}
	return nil
}

// ReadStack reads a stack.json written by WriteStack.
func ReadStack(path string) (StackReport, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return StackReport{}, fmt.Errorf("analysis: read stack: %w", err)
	}
	var rep StackReport
	if err := json.Unmarshal(data, &rep); err != nil {
		return StackReport{}, fmt.Errorf("analysis: decode stack: %w", err)
	}
	return rep, nil
}
