package cli

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"time"

	"github.com/camtordev/bunji/adapters"
	"github.com/camtordev/bunji/internal/analysis/adapter"

	"github.com/camtordev/bunji/internal/analysis"
	"github.com/camtordev/bunji/internal/analysis/introspect"
	"github.com/camtordev/bunji/internal/analysis/llmextract"
	"github.com/camtordev/bunji/internal/analysis/openapi"
	"github.com/camtordev/bunji/internal/analysis/stack"
	"github.com/camtordev/bunji/internal/analysis/treesitter"
	"github.com/camtordev/bunji/internal/assist"

	"github.com/camtordev/bunji/internal/config"
	"github.com/camtordev/bunji/internal/execution"
	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/ingest"
	"github.com/camtordev/bunji/internal/llm"
	"github.com/camtordev/bunji/internal/pipeline"
	"github.com/camtordev/bunji/internal/ready"
	"github.com/camtordev/bunji/internal/regen"
	"github.com/camtordev/bunji/internal/review"
	"github.com/camtordev/bunji/internal/seed"
	"github.com/camtordev/bunji/internal/simulators"
	"github.com/camtordev/bunji/internal/telemetry"
)

// Generator runs the generation pipeline of the generate command.
type Generator interface {
	// Generate computes the analysis key of the source, then runs the stages in its workspace.
	Generate(ctx context.Context, req GenerateRequest) (GenerateResult, error)
}

// GenerateRequest is what the generate command asks for.
type GenerateRequest struct {
	// Path is the root of the local repository. Exclusive with URL.
	Path string
	// URL is a remote repository; it needs Ref.
	URL string
	// Ref is a commit, branch or tag; empty means the current state.
	Ref string
	// Config is the validated config.yml, or its defaults.
	Config config.Config
	// Events receives the orchestrator events, for the progress printer. Optional.
	Events pipeline.EventSink
	// Asker answers the questions of the assisted flow; nil means non-interactive (CA-EJE-04.3).
	Asker execution.Asker
	// KeepRunning leaves the system of the sandbox running after the run, so bunji-replica can
	// serve it (reduced MVP, D-09). The dev stops it with docker compose down.
	KeepRunning bool
	// Force ignores the cache of the analysis key: every stage runs again (CA-REG-01.2).
	Force bool
	// HTML also writes the HTML page of the brain, brain/brain.html.
	HTML bool
	// Replica also explores the system to make the navigable replica, after the brain (D-28).
	Replica bool
	// App is a system that the dev already has running: the run visits it and starts nothing (ADR-035).
	App *RunningApp
	// Chrome is the path of the browser that visits the system; empty looks for it.
	Chrome string
	// LLMLevel is what the LLM can see to complete the brain: assist.None, assist.Map or assist.Code.
	LLMLevel string
	// ReadOnly only reads the code: nothing is built or started, and no model is needed (D-26).
	ReadOnly bool
}

// GenerateResult describes a finished run.
type GenerateResult struct {
	// Identity is the identity of the analysis.
	Identity ingest.Identity
	// Workspace is the folder of the analysis key.
	Workspace string
	// Status is the final run status, also in run.json.
	Status pipeline.RunStatus
	// Changes are the changes since the previous analysis of the repository, when the run compared them
	// (HU-REG-04).
	Changes *regen.Changes
	// CodeBrain is the path of the brain that the code alone gives. A run that failed later also has it (ADR-034).
	CodeBrain string
	// CodeBrainHTML is the path of its page, when the run was asked for it.
	CodeBrainHTML string
	// Brain is the path of the .bto brain that joins the code with the running system, when the run wrote one.
	Brain string
	// BrainHTML is the path of the HTML page of the brain, when the run was asked for it.
	BrainHTML string
}

// GeneratorDeps are the dependencies of NewGenerator. Every nil field gets a production default
// except Ingestor.
type GeneratorDeps struct {
	// Ingestor materializes the source. Required.
	Ingestor ingest.Ingestor
	// ScratchRoot holds the temporary directories of the ingest; the generate command sweeps the ones an
	// interrupted run left behind. Empty skips the sweep.
	ScratchRoot string
	// AdaptersDir is the folder of the adapters the user added (HU-ANA-06); empty means only the embedded ones.
	AdaptersDir string
	// Detector finds the stack of the project for the analysis stage; defaults to the embedded rules.
	Detector analysis.Detector
	// LLM, when set, enables the fallback extractor for files no adapter covers (HU-ANA-05).
	LLM llm.Gateway
	// Extractors extract facts in the analysis stage; defaults to tree-sitter with the embedded adapters.
	Extractors []analysis.Extractor
	// CacheDir returns the user cache folder; defaults to os.UserCacheDir.
	CacheDir func() (string, error)
	// Clock stamps run.json; defaults to the system clock.
	Clock pipeline.Clock
	// Logger is the injected logger.
	Logger *slog.Logger
	// LogHandler builds the handler of each stage log file; defaults to the telemetry logger, which masks
	// secrets (HU-ORQ-04).
	LogHandler pipeline.HandlerFactory
	// Runner starts the system in the sandbox; nil runs only the ingest stage.
	Runner execution.Runner
	// Seeder prepares the data; nil skips the seed stage.
	Seeder seed.Seeder
	// Launcher starts the browser of the exploration; nil skips the explore and model stages, which
	// also need the seed stage.
	Launcher explore.Launcher
	// Synthetic fills the tables the seeders left empty; Wire sets it for each run.
	Synthetic *seed.Synthetic
	// Prepare are the stages that run before the execution; Wire sets them for each run.
	Prepare []pipeline.Stage
	// Wire builds, for each run, the pieces that depend on config.yml: the LLM gateway, the isolated runner,
	// the synthetic data and the sweep. Nil keeps the dependencies as given.
	Wire WireFunc
}

// LocalGenerator generates from a local repository: ingest, execution, seed, explore and model. The
// system started by the execution stage keeps running through the exploration and is stopped when
// the run ends.
type LocalGenerator struct {
	deps GeneratorDeps
	// adapters are the loaded adapters, for the introspection of the running system.
	adapters []adapter.Adapter
	// covered are the frameworks that have an adapter; the LLM extractor leaves them alone.
	covered []string
}

var _ Generator = (*LocalGenerator)(nil)

// NewGenerator returns a LocalGenerator wired with deps.
func NewGenerator(deps GeneratorDeps) *LocalGenerator {
	if deps.CacheDir == nil {
		deps.CacheDir = os.UserCacheDir
	}
	if deps.Logger == nil {
		deps.Logger = slog.New(slog.DiscardHandler)
	}
	rules := adapter.LoadAll(adapters.Files(), deps.AdaptersDir)
	for _, p := range rules.Problems {
		deps.Logger.Warn("adapter not loaded", "file", p.File, "line", p.Line, "reason", p.Reason)
	}
	if deps.Extractors == nil {
		deps.Extractors = []analysis.Extractor{openapi.New(deps.Logger)}
		if ex, _ := treesitter.New(rules.Adapters, deps.Logger); ex != nil {
			deps.Extractors = append(deps.Extractors, ex)
		}
		if deps.LLM != nil {
			covered := coveredFrameworks(rules.Adapters)
			deps.Extractors = append(deps.Extractors, llmextract.New(deps.LLM, covered, deps.Logger))
		}
	}
	if deps.Detector == nil {
		if d, err := stack.New(rules.Files); err == nil {
			deps.Detector = d
		}
	}
	if deps.Clock == nil {
		deps.Clock = pipeline.SystemClock{}
	}
	if deps.LogHandler == nil {
		deps.LogHandler = func(w io.Writer) slog.Handler {
			return telemetry.NewLogger(w, telemetry.LoggerOptions{}).Handler()
		}
	}
	listed, problems := adapter.Introspections(rules.Files)
	for _, p := range problems {
		deps.Logger.Warn("introspection not loaded", "file", p.File, "line", p.Line, "reason", p.Reason)
	}
	// An adapter goes after, so its introspection wins over the general one.
	return &LocalGenerator{deps: deps, adapters: append(listed, rules.Adapters...),
		covered: coveredFrameworks(rules.Adapters)}
}

// Generate identifies the source, opens the workspace of its key and runs the pipeline there. The
// workspace lives in the user cache folder, never in the repository of the dev.
func (g *LocalGenerator) Generate(ctx context.Context, req GenerateRequest) (GenerateResult, error) {
	if g.deps.Ingestor == nil {
		return GenerateResult{}, fmt.Errorf("cli: generate: %w", ErrNotImplemented)
	}
	g.sweepScratch()
	src := ingest.Source{
		Path: req.Path, URL: req.URL, Ref: req.Ref, ConfigHash: req.Config.Hash(), MaxBytes: req.Config.MaxRepoBytes(),
	}
	id, err := g.deps.Ingestor.Identify(ctx, src)
	if err != nil {
		return GenerateResult{}, fmt.Errorf("cli: identify source: %w", err)
	}
	ws, err := pipeline.DefaultWorkspace(g.deps.CacheDir, id.Key)
	if err != nil {
		return GenerateResult{}, fmt.Errorf("cli: workspace: %w", err)
	}
	if req.Force {
		if err := ws.Forget(); err != nil {
			return GenerateResult{}, fmt.Errorf("cli: forced regeneration: %w", err)
		}
	}
	run, err := g.wired(ctx, req, WireRequest{Config: req.Config, Workspace: ws.Root(), RepoID: id.RepoID})
	if err != nil {
		return GenerateResult{}, err
	}
	if err := forgetFailedVisit(ws); err != nil {
		return GenerateResult{}, err
	}
	stages, exec := run.stages(req, src, id)
	if exec != nil && !req.KeepRunning {
		defer run.stop(ctx, exec)
	}
	orch, err := pipeline.New(pipeline.Config{
		Workspace:  ws,
		Stages:     stages,
		Clock:      g.deps.Clock,
		Events:     req.Events,
		Logger:     g.deps.Logger,
		LogHandler: g.deps.LogHandler,
	})
	if err != nil {
		return GenerateResult{}, fmt.Errorf("cli: pipeline: %w", err)
	}
	st, err := orch.Run(ctx)
	res := GenerateResult{Identity: id, Workspace: ws.Root(), Status: st,
		CodeBrain: brainPath(ws.Root(), readStageName, codeBrainFile),
		Brain:     brainPath(ws.Root(), brainStageName, brainFile)}
	if req.HTML {
		res.BrainHTML = brainPath(ws.Root(), brainStageName, brainFile+brainPageExt)
		res.CodeBrainHTML = brainPath(ws.Root(), readStageName, codeBrainFile+brainPageExt)
	}
	if err != nil {
		return res, fmt.Errorf("cli: run pipeline: %w", err)
	}
	if !req.Replica {
		return res, nil // there is no published model to compare or to record
	}
	g.record(id)
	res.Changes = readChanges(ws.Root())
	return res, nil
}

// wired returns the generator with what depends on the configuration of the run. A run that only reads the code needs
// nothing of it.
func (g *LocalGenerator) wired(ctx context.Context, req GenerateRequest, with WireRequest) (*LocalGenerator, error) {
	if g.deps.Wire == nil || req.ReadOnly {
		return g, nil
	}
	with.OnlyLLM = req.App != nil
	if with.OnlyLLM && req.LLMLevel == assist.None {
		return g, nil
	}
	w, err := g.deps.Wire(ctx, with)
	if err != nil {
		return nil, fmt.Errorf("cli: prepare run: %w", err)
	}
	g.sweep(ctx, w)
	return g.withWiring(w), nil
}

// stages returns the stages of the run and the execution stage, when there is one.
func (g *LocalGenerator) stages(req GenerateRequest, src ingest.Source, id ingest.Identity) (
	[]pipeline.Stage, *execution.Stage) {
	stages := []pipeline.Stage{ingest.NewStage(g.deps.Ingestor, src, id)}
	read, visit, whole := brainStages(req, projectName(id.RepoID))
	whole.help = helper{gateway: g.deps.LLM, level: req.LLMLevel, name: req.Config.LLM.Model}
	switch {
	case req.App != nil:
		return append(stages, read, visit, whole), nil
	case req.ReadOnly:
		return append(stages, read), nil
	}
	if g.deps.Runner == nil {
		return stages, nil
	}
	stages = append(stages, read)
	if g.deps.Detector != nil {
		stages = append(stages, analysis.NewStage(g.deps.Detector, g.deps.Extractors...))
	}
	stages = append(stages, g.deps.Prepare...)
	exec := execution.NewStage(g.deps.Runner, execution.StageOptions{Env: req.Config.Env, Asker: req.Asker})
	stages = append(stages, exec)
	if g.deps.Seeder == nil {
		return stages, exec
	}
	static := g.deps.Detector != nil
	if static {
		stages = append(stages, introspect.NewBootStage(introspect.StageOptions{Adapters: g.adapters}))
	}
	agent := g.deps.LLM != nil && g.deps.Launcher != nil && len(req.Config.Roles) > 0 // D-25
	data := seed.NewStage(g.deps.Seeder, seed.StageOptions{
		Commands: req.Config.Seed.Commands, Roles: seedRoles(req.Config.Roles), Asker: req.Asker,
		Synthetic: g.synthetic(req.Config), Tolerant: agent,
	})
	stages = append(stages, data)
	var routeFacts []pipeline.ArtifactRef
	if static {
		stages = append(stages, introspect.NewStage(introspect.StageOptions{Adapters: g.adapters, AfterBoot: true}))
		routeFacts = []pipeline.ArtifactRef{analysis.FactsArtifact(), introspect.FactsArtifact()}
	}
	if g.deps.Launcher != nil {
		opts := explore.StageOptions{Launcher: g.deps.Launcher, Language: req.Config.Language,
			Exclude: req.Config.ExcludePaths, Limits: exploreLimits(req.Config.Explore),
			Granularity: explore.Granularity(req.Config.Explore.Granularity), LLM: g.deps.LLM,
			RouteFacts: routeFacts, Regen: true, Authority: authorityOf(g.deps.Prepare)}
		// With nobody to ask and no model, the stage could only check, which the visit does.
		if agent || req.Asker != nil && len(req.Config.Roles) > 0 {
			free := g.deps.LLM
			if !req.Config.LLMConfig().FreeAgent() {
				free = nil // a small model of this machine only chooses (llm.agent)
			}
			stages = append(stages, ready.NewStage(free, explore.NewLoginCheck(opts), data).WithAsker(req.Asker))
			opts.Users = ready.UsersArtifact()
			visit.users = opts.Users
		}
		// The brain goes before the replica, so a failure of the replica does not take it away.
		whole.tried = true
		stages = append(append(stages, visit, newFormStage(opts, visit.limit), whole),
			g.replicaStages(req, id, opts, static)...)
	}
	return stages, exec
}

// replicaStages are the stages that make the navigable replica, only when the run asks for it (D-28).
func (g *LocalGenerator) replicaStages(req GenerateRequest, id ingest.Identity, opts explore.StageOptions,
	static bool) []pipeline.Stage {
	if !req.Replica {
		return nil
	}
	return []pipeline.Stage{g.regenStage(req, id), explore.NewStage(opts),
		modelStage{static: static, introspect: static, regen: true},
		reviewStage{decisions: decisionsPath(req), lang: req.Config.Language, standalone: !req.KeepRunning,
			regen: true}}
}

// authorityOf is the certificate of the simulators when a stage of the run creates it.
func authorityOf(stages []pipeline.Stage) pipeline.ArtifactRef {
	for _, s := range stages {
		if s.Name() == simulators.StageName {
			return simulators.TrustArtifact()
		}
	}
	return pipeline.ArtifactRef{}
}

// decisionsPath is the review.yml the dev edits: the one of the local repository, or the one of the copy
// for a remote repository.
func decisionsPath(req GenerateRequest) string {
	if req.Path == "" {
		return ""
	}
	return review.Path(req.Path)
}

// exploreLimits maps the explore section of config.yml; 0 keeps the defaults of the stage.
func exploreLimits(e config.Explore) explore.Limits {
	return explore.Limits{MaxStates: e.MaxStates, Timeout: time.Duration(e.TimeoutMinutes) * time.Minute}
}

// stop removes the containers of the run, also when the context was cancelled.
func (g *LocalGenerator) stop(ctx context.Context, exec *execution.Stage) {
	if err := exec.Stop(context.WithoutCancel(ctx)); err != nil && g.deps.Logger != nil {
		g.deps.Logger.WarnContext(ctx, "stop sandbox", "error", err)
	}
}

func seedRoles(roles []config.Role) []seed.Role {
	out := make([]seed.Role, 0, len(roles))
	for _, r := range roles {
		role := seed.Role{Name: r.Name}
		for _, u := range r.Users {
			role.Users = append(role.Users, seed.User{Login: u.Login, Password: u.Password})
		}
		out = append(out, role)
	}
	return out
}

// sweepScratch removes the scratch directories of runs that were killed before they could clean up
// (CA-ING-04.1). A failure is only logged: it must not stop the generation.
func (g *LocalGenerator) sweepScratch() {
	if g.deps.ScratchRoot == "" {
		return
	}
	removed, err := (ingest.Scratch{Root: g.deps.ScratchRoot}).Sweep()
	if err != nil && g.deps.Logger != nil {
		g.deps.Logger.Warn("scratch sweep failed", "error", err)
	}
	if len(removed) > 0 && g.deps.Logger != nil {
		g.deps.Logger.Info("removed orphan scratch directories", "count", len(removed))
	}
}

// coveredFrameworks lists the frameworks that have an adapter; the LLM extractor leaves them alone.
func coveredFrameworks(list []adapter.Adapter) []string {
	var out []string
	for _, a := range list {
		out = append(out, a.Frameworks...)
	}
	return out
}

// synthetic returns the options of the synthetic data with the language of the run; nil when the run has none.
func (g *LocalGenerator) synthetic(cfg config.Config) *seed.Synthetic {
	if g.deps.Synthetic == nil {
		return nil
	}
	syn := *g.deps.Synthetic
	if syn.Lang == "" {
		syn.Lang = cfg.Language
	}
	return &syn
}
