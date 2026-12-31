package cli

import (
	"context"

	"github.com/camtordev/bunji/internal/analysis"
	"github.com/camtordev/bunji/internal/analysis/llmextract"
	"github.com/camtordev/bunji/internal/config"
	"github.com/camtordev/bunji/internal/execution"
	"github.com/camtordev/bunji/internal/llm"
	"github.com/camtordev/bunji/internal/pipeline"
	"github.com/camtordev/bunji/internal/seed"
)

// WireRequest is what the generator knows when it builds the pieces that depend on config.yml.
type WireRequest struct {
	// Config is the validated config.yml of the run.
	Config config.Config
	// Workspace is the folder of the analysis key, where the usage records of the run are kept.
	Workspace string
	// RepoID identifies the repository; it is stable across versions of the tool.
	RepoID string
	// OnlyLLM asks only for the gateway: the run visits a system that is already running and starts nothing.
	OnlyLLM bool
}

// Wiring are the pieces of one run that depend on config.yml. A nil field keeps what GeneratorDeps has.
type Wiring struct {
	// Runner starts the system, with the repair agent and the isolation of the sandbox.
	Runner execution.Runner
	// LLM is the gateway of the stages that use a model; nil when no provider is configured.
	LLM llm.Gateway
	// Synthetic fills the tables the seeders left empty.
	Synthetic *seed.Synthetic
	// Prepare are stages that run before the execution, like the one of the simulators.
	Prepare []pipeline.Stage
	// Sweep removes what earlier runs left behind (CA-EJE-09.3); it runs before the stages.
	Sweep func(ctx context.Context) ([]string, error)
}

// WireFunc builds the Wiring of a run.
type WireFunc func(ctx context.Context, req WireRequest) (Wiring, error)

// withWiring returns a generator for one run that uses w over the dependencies of g.
func (g *LocalGenerator) withWiring(w Wiring) *LocalGenerator {
	cp := *g
	if w.Runner != nil {
		cp.deps.Runner = w.Runner
	}
	cp.deps.Synthetic = w.Synthetic
	cp.deps.Prepare = w.Prepare
	if w.LLM != nil {
		cp.deps.LLM = w.LLM
		cp.deps.Extractors = append(append([]analysis.Extractor(nil), g.deps.Extractors...),
			llmextract.New(w.LLM, g.covered, g.deps.Logger))
	}
	return &cp
}

// sweep removes the leftovers of earlier runs. A failure is only logged: it must not stop the generation.
func (g *LocalGenerator) sweep(ctx context.Context, w Wiring) {
	if w.Sweep == nil {
		return
	}
	cleaned, err := w.Sweep(ctx)
	if err != nil {
		g.deps.Logger.WarnContext(ctx, "sandbox sweep failed", "error", err)
	}
	if len(cleaned) > 0 {
		g.deps.Logger.InfoContext(ctx, "removed orphan sandboxes", "count", len(cleaned))
	}
}
