package execution

import (
	"context"
	"path/filepath"
	"sync"

	"github.com/camtordev/bunji/internal/analysis"

	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/ingest"
	"github.com/camtordev/bunji/internal/pipeline"
)

// StageName is the pipeline stage that starts the system.
const StageName = "execution"

// RecipeArtifact is the recipe saved by the stage, associated with the analysis key (CA-EJE-05.1).
func RecipeArtifact() pipeline.ArtifactRef {
	return pipeline.ArtifactRef{Stage: StageName, Name: recipe.FileName, FormatVersion: recipe.FormatVersion}
}

// SystemArtifact is system.json, the running system.
func SystemArtifact() pipeline.ArtifactRef {
	return pipeline.ArtifactRef{Stage: StageName, Name: SystemFile, FormatVersion: 1}
}

// ReportArtifact is report.json, the attempts and questions of the cascade.
func ReportArtifact() pipeline.ArtifactRef {
	return pipeline.ArtifactRef{Stage: StageName, Name: ReportFile, FormatVersion: 1}
}

// StageOptions configure NewStage.
type StageOptions struct {
	// Env holds the non-secret variables of config.yml.
	Env map[string]string
	// Asker answers questions; nil means non-interactive.
	Asker Asker
}

// Stage is the pipeline stage that prepares and starts the system. The system keeps running after
// the stage; whoever runs the pipeline stops it with Stop.
type Stage struct {
	runner Runner
	opts   StageOptions

	mu  sync.Mutex
	sys *System
}

var (
	_ pipeline.Stage   = (*Stage)(nil)
	_ pipeline.Reviver = (*Stage)(nil)
)

// NewStage returns the execution stage.
func NewStage(runner Runner, opts StageOptions) *Stage { return &Stage{runner: runner, opts: opts} }

// Name returns StageName.
func (s *Stage) Name() string { return StageName }

// Inputs returns the isolated copy of the source, its identity and its stack.
func (s *Stage) Inputs() []pipeline.ArtifactRef {
	return []pipeline.ArtifactRef{ingest.SourceArtifact(), ingest.IdentityArtifact(), analysis.StackArtifact()}
}

// Outputs returns recipe.yml, system.json, report.json and pending.json.
func (s *Stage) Outputs() []pipeline.ArtifactRef {
	return []pipeline.ArtifactRef{RecipeArtifact(), SystemArtifact(), ReportArtifact(), PendingArtifact()}
}

// Run prepares and starts the system of the ingested source.
func (s *Stage) Run(ctx context.Context, env pipeline.StageEnv) error {
	src := env.InputPath(ingest.SourceArtifact())
	plan, err := s.runner.Prepare(ctx, Project{
		Key: env.Workspace.AnalysisKey(), SrcDir: src, WorkDir: env.Dir,
		StackPath:  env.InputPath(analysis.StackArtifact()),
		CommitDate: ingest.ReadCommitDate(env.InputPath(ingest.IdentityArtifact())),
		RecipePath: filepath.Join(src, ".bunji", recipe.FileName), Env: s.opts.Env, Asker: s.opts.Asker,
	})
	if err != nil {
		return err
	}
	sys, err := s.runner.Start(ctx, plan)
	if err != nil {
		return err
	}
	s.mu.Lock()
	s.sys = sys
	s.mu.Unlock()
	env.Logger.InfoContext(ctx, "system running", "url", sys.URL, "method", plan.Recipe.Method)
	return nil
}

// Revive starts the system again from the recipe saved by an earlier Run, without questions or the LLM.
// The orchestrator calls it when it reuses this stage but a later stage needs the system running, and when a later
// stage changed the recipe (Amend): then the system that runs is stopped first. A failure makes the orchestrator run
// the stage again.
func (s *Stage) Revive(ctx context.Context, env pipeline.StageEnv) error {
	if err := s.Stop(ctx); err != nil {
		return err
	}
	rc, err := recipe.Load(filepath.Join(env.Dir, recipe.FileName))
	if err != nil {
		return err
	}
	project := Project{Key: env.Workspace.AnalysisKey(), SrcDir: env.InputPath(ingest.SourceArtifact()),
		WorkDir: env.Dir, Env: s.opts.Env}
	sys, err := s.runner.Start(ctx, &Plan{Recipe: rc, project: project})
	if err != nil {
		return err
	}
	s.mu.Lock()
	s.sys = sys
	s.mu.Unlock()
	env.Logger.InfoContext(ctx, "system revived", "url", sys.URL, "method", rc.Method)
	return nil
}

// Stop stops the system started by Run, if any.
func (s *Stage) Stop(ctx context.Context) error {
	s.mu.Lock()
	sys := s.sys
	s.sys = nil
	s.mu.Unlock()
	return s.runner.Stop(ctx, sys)
}
