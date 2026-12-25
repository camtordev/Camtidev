package analysis

import (
	"context"
	"encoding/json"
	"fmt"
	"os"

	"github.com/camtordev/bunji/internal/analysis/mount"
	"github.com/camtordev/bunji/internal/ingest"
	"github.com/camtordev/bunji/internal/pipeline"
)

// Names of the stage and its artifacts in the workspace.
const (
	// StageName is the pipeline stage that analyzes the copy of the source.
	StageName = "analysis"
	// StackFileName is the artifact with the StackReport as JSON.
	StackFileName = "stack.json"
	// FactsFileName is the artifact with the static facts (HU-ANA-04).
	FactsFileName = "facts.json"
	// UnparsedFileName is the artifact with the files that could not be parsed (CA-ANA-04.3).
	UnparsedFileName = "unparsed.json"
	// SourcesFileName is the artifact with what each source of facts found (CA-ANA-03.2).
	SourcesFileName = "sources.json"
	// LLMPendingFileName is the artifact with the files the LLM extractor did not reach (CA-ANA-05.3).
	LLMPendingFileName = "llm-pending.json"
	// FormatVersion is the format version of facts.json and unparsed.json.
	FormatVersion = 1
)

// FactsArtifact is facts.json, the facts of the static analysis, produced by the analysis stage.
func FactsArtifact() pipeline.ArtifactRef {
	return pipeline.ArtifactRef{Stage: StageName, Name: FactsFileName, FormatVersion: FormatVersion}
}

// UnparsedArtifact is unparsed.json, produced by the analysis stage.
func UnparsedArtifact() pipeline.ArtifactRef {
	return pipeline.ArtifactRef{Stage: StageName, Name: UnparsedFileName, FormatVersion: FormatVersion}
}

// SourcesArtifact is sources.json, what each source of facts found, produced by the analysis stage.
func SourcesArtifact() pipeline.ArtifactRef {
	return pipeline.ArtifactRef{Stage: StageName, Name: SourcesFileName, FormatVersion: FormatVersion}
}

// LLMPendingArtifact is llm-pending.json, produced by the analysis stage.
func LLMPendingArtifact() pipeline.ArtifactRef {
	return pipeline.ArtifactRef{Stage: StageName, Name: LLMPendingFileName, FormatVersion: FormatVersion}
}

// StackArtifact is stack.json, the stack of the project, produced by the analysis stage.
func StackArtifact() pipeline.ArtifactRef {
	return pipeline.ArtifactRef{Stage: StageName, Name: StackFileName, FormatVersion: 1}
}

// Stage is the pipeline stage that analyzes the isolated copy (HU-ANA-01).
type Stage struct {
	detector   Detector
	extractors []Extractor
}

var _ pipeline.Stage = (*Stage)(nil)

// NewStage returns the analysis stage: it detects the stack with detector and extracts facts with each extractor,
// in order.
func NewStage(detector Detector, extractors ...Extractor) *Stage {
	return &Stage{detector: detector, extractors: extractors}
}

// Name returns StageName.
func (s *Stage) Name() string { return StageName }

// Inputs returns the isolated copy of the source.
func (s *Stage) Inputs() []pipeline.ArtifactRef {
	return []pipeline.ArtifactRef{ingest.SourceArtifact()}
}

// Outputs returns stack.json, facts.json and unparsed.json.
func (s *Stage) Outputs() []pipeline.ArtifactRef {
	return []pipeline.ArtifactRef{
		StackArtifact(), FactsArtifact(), UnparsedArtifact(), SourcesArtifact(), LLMPendingArtifact(),
	}
}

// Run detects the stack of the copy and writes stack.json. The analysis never writes to the copy.
func (s *Stage) Run(ctx context.Context, env pipeline.StageEnv) error {
	src := env.InputPath(ingest.SourceArtifact())
	rep, err := s.detector.DetectStack(ctx, src)
	if err != nil {
		return fmt.Errorf("analysis: %w", err)
	}
	if err := WriteStack(env.OutputPath(StackFileName), rep); err != nil {
		return err
	}
	env.Logger.InfoContext(ctx, "stack detected", "components", len(rep.Components), "databases", len(rep.Databases),
		"unknown", len(rep.Unknown))
	all, err := s.extract(ctx, env, src, rep)
	if err != nil {
		return err
	}
	if err := writeJSON(env.OutputPath(FactsFileName), map[string]any{"formatVersion": FormatVersion,
		"facts": all.Facts}); err != nil {
		return err
	}
	env.Logger.InfoContext(ctx, "facts extracted", "facts", len(all.Facts), "unparsed", len(all.Unparsed))
	if err := writeJSON(env.OutputPath(LLMPendingFileName), map[string]any{"formatVersion": FormatVersion,
		"files": all.Pending}); err != nil {
		return err
	}
	if err := writeJSON(env.OutputPath(SourcesFileName), map[string]any{"formatVersion": FormatVersion,
		"sources": all.Sources}); err != nil {
		return err
	}
	return writeJSON(env.OutputPath(UnparsedFileName), map[string]any{"formatVersion": FormatVersion,
		"files": all.Unparsed})
}

// extract runs every extractor in order, gives the route facts of a mounted file their full path and adds what only
// the code as a whole says.
func (s *Stage) extract(ctx context.Context, env pipeline.StageEnv, src string, rep StackReport) (Extraction, error) {
	all := Extraction{Facts: []Fact{}, Unparsed: []Unparsed{}, Sources: []Source{}, Pending: []string{}}
	for _, ex := range s.extractors {
		got, err := ex.Extract(ctx, src, rep)
		if err != nil {
			return all, fmt.Errorf("analysis: extract: %w", err)
		}
		all.Facts = append(all.Facts, got.Facts...)
		all.Unparsed = append(all.Unparsed, got.Unparsed...)
		all.Sources = append(all.Sources, got.Sources...)
		all.Pending = append(all.Pending, got.Pending...)
	}
	table, err := mount.Scan(ctx, src)
	if err != nil {
		return all, fmt.Errorf("analysis: route prefixes: %w", err)
	}
	var rewritten int
	all.Facts, rewritten = WithMounts(all.Facts, table)
	env.Logger.InfoContext(ctx, "route prefixes resolved", "rewritten", rewritten)
	read, err := codeFacts(ctx, src, rep, all.Facts, table)
	if err != nil {
		return all, fmt.Errorf("analysis: read the code: %w", err)
	}
	all.Facts = append(all.Facts, read...)
	env.Logger.InfoContext(ctx, "guards and rules of the code read", "facts", len(read))
	return all, nil
}

// WriteStack writes the report as indented JSON.
func WriteStack(path string, rep StackReport) error { return writeJSON(path, rep) }

func writeJSON(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return fmt.Errorf("analysis: encode %s: %w", path, err)
	}
	if err := os.WriteFile(path, append(data, '\n'), 0o600); err != nil {
		return fmt.Errorf("analysis: write %s: %w", path, err)
	}
	return nil
}

// ReadFacts reads a facts.json written by the analysis stage.
func ReadFacts(path string) ([]Fact, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("analysis: read facts: %w", err)
	}
	var doc struct {
		Facts []Fact `json:"facts"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("analysis: decode facts: %w", err)
	}
	return doc.Facts, nil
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
