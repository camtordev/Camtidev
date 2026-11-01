package cli

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"

	"github.com/camtordev/camtidev/internal/config"
	"github.com/camtordev/camtidev/internal/ingest"
	"github.com/camtordev/camtidev/internal/pipeline"
	"github.com/camtordev/camtidev/internal/telemetry"
)

// Generator runs the generation pipeline of the generate command.
type Generator interface {
	// Generate computes the analysis key of the source, then runs the stages in its workspace.
	Generate(ctx context.Context, req GenerateRequest) (GenerateResult, error)
}

// GenerateRequest is what the generate command asks for.
type GenerateRequest struct {
	// Path is the root of the local repository.
	Path string
	// Ref is a commit, branch or tag; empty means the current state.
	Ref string
	// Config is the validated config.yml, or its defaults.
	Config config.Config
	// Events receives the orchestrator events, for the progress printer. Optional.
	Events pipeline.EventSink
}

// GenerateResult describes a finished run.
type GenerateResult struct {
	// Identity is the identity of the analysis.
	Identity ingest.Identity
	// Workspace is the folder of the analysis key.
	Workspace string
	// Status is the final run status, also in run.json.
	Status pipeline.RunStatus
}

// GeneratorDeps are the dependencies of NewGenerator. Every nil field gets a production default
// except Ingestor.
type GeneratorDeps struct {
	// Ingestor materializes the source. Required.
	Ingestor ingest.Ingestor
	// CacheDir returns the user cache folder; defaults to os.UserCacheDir.
	CacheDir func() (string, error)
	// Clock stamps run.json; defaults to the system clock.
	Clock pipeline.Clock
	// Logger is the injected logger.
	Logger *slog.Logger
	// LogHandler builds the handler of each stage log file; defaults to the telemetry logger, which masks
	// secrets (HU-ORQ-04).
	LogHandler pipeline.HandlerFactory
}

// LocalGenerator generates from a local repository: ingest, then the later stages as they are built.
type LocalGenerator struct {
	deps GeneratorDeps
}

var _ Generator = (*LocalGenerator)(nil)

// NewGenerator returns a LocalGenerator wired with deps.
func NewGenerator(deps GeneratorDeps) *LocalGenerator {
	if deps.CacheDir == nil {
		deps.CacheDir = os.UserCacheDir
	}
	if deps.Clock == nil {
		deps.Clock = pipeline.SystemClock{}
	}
	if deps.LogHandler == nil {
		deps.LogHandler = func(w io.Writer) slog.Handler {
			return telemetry.NewLogger(w, telemetry.LoggerOptions{}).Handler()
		}
	}
	return &LocalGenerator{deps: deps}
}

// Generate identifies the source, opens the workspace of its key and runs the pipeline there. The
// workspace lives in the user cache folder, never in the repository of the dev.
func (g *LocalGenerator) Generate(ctx context.Context, req GenerateRequest) (GenerateResult, error) {
	if g.deps.Ingestor == nil {
		return GenerateResult{}, fmt.Errorf("cli: generate: %w", ErrNotImplemented)
	}
	src := ingest.Source{Path: req.Path, Ref: req.Ref, ConfigHash: req.Config.Hash()}
	id, err := g.deps.Ingestor.Identify(ctx, src)
	if err != nil {
		return GenerateResult{}, fmt.Errorf("cli: identify source: %w", err)
	}
	ws, err := pipeline.DefaultWorkspace(g.deps.CacheDir, id.Key)
	if err != nil {
		return GenerateResult{}, fmt.Errorf("cli: workspace: %w", err)
	}
	orch, err := pipeline.New(pipeline.Config{
		Workspace:  ws,
		Stages:     []pipeline.Stage{ingest.NewStage(g.deps.Ingestor, src, id)},
		Clock:      g.deps.Clock,
		Events:     req.Events,
		Logger:     g.deps.Logger,
		LogHandler: g.deps.LogHandler,
	})
	if err != nil {
		return GenerateResult{}, fmt.Errorf("cli: pipeline: %w", err)
	}
	st, err := orch.Run(ctx)
	res := GenerateResult{Identity: id, Workspace: ws.Root(), Status: st}
	if err != nil {
		return res, fmt.Errorf("cli: run pipeline: %w", err)
	}
	return res, nil
}
