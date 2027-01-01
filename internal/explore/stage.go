package explore

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/camtordev/bunji/internal/dbclone"
	"github.com/camtordev/bunji/internal/execution"
	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/llm"
	"github.com/camtordev/bunji/internal/model"
	"github.com/camtordev/bunji/internal/pipeline"
	"github.com/camtordev/bunji/internal/regen"
	"github.com/camtordev/bunji/internal/seed"
)

// Names of the stage and its artifacts.
const (
	// StageName is the pipeline stage that explores the system.
	StageName = "explore"
	// ReportFile is the report: logins, routes, coverage, content and limits.
	ReportFile = "report.json"
	// PendingFile lists the visits and clicks left undone when a limit cut the run (HU-EXP-08).
	PendingFile = "pending.json"
	// InputFile is the model input: entities and claims for the model Builder.
	InputFile = "model-input.json"
	// EvidenceDir holds screenshots/<state ID>.png and network/<request ID>.json.
	EvidenceDir = model.EvidenceDirName
)

// InputArtifact is the model input written by the stage, read by the model stage.
func InputArtifact() pipeline.ArtifactRef {
	return pipeline.ArtifactRef{Stage: StageName, Name: InputFile, FormatVersion: 1}
}

// EvidenceArtifact is the evidence folder written by the stage.
func EvidenceArtifact() pipeline.ArtifactRef {
	return pipeline.ArtifactRef{Stage: StageName, Name: EvidenceDir, FormatVersion: 1}
}

// IndexArtifact is evidence-index.json, the screenshot hashes (D-06).
func IndexArtifact() pipeline.ArtifactRef {
	return pipeline.ArtifactRef{Stage: StageName, Name: model.EvidenceIndexFileName, FormatVersion: 1}
}

// ReportArtifact is report.json.
func ReportArtifact() pipeline.ArtifactRef {
	return pipeline.ArtifactRef{Stage: StageName, Name: ReportFile, FormatVersion: 1}
}

// users is the artifact with the credentials of the test users.
func (s *Stage) users() pipeline.ArtifactRef {
	if s.opts.Users.Name != "" {
		return s.opts.Users
	}
	return seed.UsersArtifact()
}

// StageOptions configure NewStage.
type StageOptions struct {
	// Launcher starts the browser. Required.
	Launcher Launcher
	// Language is the language of config.yml, for the pages that do not declare theirs.
	Language string
	// Exclude are the exclude_paths of config.yml.
	Exclude []string
	// Limits are the explore limits of config.yml.
	Limits Limits
	// Clock measures the time limit; nil means the system clock.
	Clock Clock
	// Granularity is the explore granularity of config.yml (HU-EXP-02).
	Granularity Granularity
	// LLM fills forms with coherent data (HU-EXP-07); nil uses deterministic values.
	LLM llm.Gateway
	// Resetter, when set, replaces the reset of the sandbox database around destructive actions
	// (HU-EXP-04), such as in tests.
	Resetter Resetter
	// RouteFacts are facts.json artifacts of the analysis and the introspection: their GET routes are declared
	// routes, so the ones no link reaches end up unreachable (CA-EXP-05.2).
	RouteFacts []pipeline.ArtifactRef
	// Forms, when set, makes the run only to learn from forms: it returns the routes that have one, as patterns, and an
	// address of each. Its Inputs are the artifacts that it reads.
	Forms       func(env pipeline.StageEnv) (patterns, addresses []string, err error)
	FormsInputs []pipeline.ArtifactRef
	// Regen reads regen/plan.json: a partial plan explores only the routes of the affected screens (HU-REG-02).
	Regen bool
	// Authority is the folder with the certificate of the authority of the simulators, when the run has them: the
	// browser then opens the simulated login providers. The zero value means no simulators.
	Authority pipeline.ArtifactRef
	// Users is the artifact with the test users; the zero value is the one of the seed stage.
	Users pipeline.ArtifactRef
}

// Stage is the pipeline stage that explores the running system.
type Stage struct {
	opts StageOptions
}

var _ pipeline.Stage = (*Stage)(nil)

// NewStage returns the explore stage.
func NewStage(opts StageOptions) *Stage { return &Stage{opts: opts} }

// Name returns StageName.
func (s *Stage) Name() string { return StageName }

// Inputs returns the running system, its recipe and the test users.
func (s *Stage) Inputs() []pipeline.ArtifactRef {
	in := []pipeline.ArtifactRef{execution.SystemArtifact(), execution.RecipeArtifact(), s.users()}
	if s.opts.Regen {
		in = append(in, regen.PlanArtifact())
	}
	if s.opts.Authority.Name != "" {
		in = append(in, s.opts.Authority)
	}
	return append(append(in, s.opts.FormsInputs...), s.opts.RouteFacts...)
}

// Outputs returns the model input, the evidence, its index and the report.
func (s *Stage) Outputs() []pipeline.ArtifactRef {
	return []pipeline.ArtifactRef{InputArtifact(), EvidenceArtifact(), IndexArtifact(), ReportArtifact()}
}

// Run starts the browser on the network of the sandbox, explores and writes the artifacts. The
// browser is stopped before the stage ends, so the sandbox can be removed.
func (s *Stage) Run(ctx context.Context, env pipeline.StageEnv) error {
	if s.opts.Launcher == nil {
		return fmt.Errorf("%w: no browser launcher", ErrInvalidInput)
	}
	sys, err := execution.LoadSystem(env.InputPath(execution.SystemArtifact()), nil)
	if err != nil {
		return err
	}
	rc, err := recipe.Load(env.InputPath(execution.RecipeArtifact()))
	if err != nil {
		return fmt.Errorf("explore: %w", err)
	}
	roles, err := loadRoles(env.InputPath(s.users()))
	if err != nil {
		return err
	}
	in, err := s.scope(env)
	if err != nil {
		return err
	}
	target := TargetOf(sys, rc)
	if err := s.simulatedProviders(env, sys, rc, &target); err != nil {
		return err
	}
	deps := Deps{Clock: s.opts.Clock, Logger: env.Logger, LLM: s.opts.LLM,
		Resetter: s.resetter(ctx, sys, rc, env.Logger), Outbox: outboxOf(sys, rc)}
	in.AnalysisKey, in.Roles = env.Workspace.AnalysisKey(), roles
	in.Exclude, in.Limits, in.Granularity = s.opts.Exclude, s.opts.Limits, s.opts.Granularity
	in.Language, in.ProviderLogin = s.opts.Language, len(target.Hosts) > 0
	res, closeErr, err := s.browse(ctx, target, deps, in)
	if errors.Is(err, ErrBrowser) && ctx.Err() == nil {
		env.Logger.WarnContext(ctx, "the browser failed, exploring again with another one", "error", err)
		res, closeErr, err = s.browse(ctx, target, deps, in)
	}
	if err != nil {
		return errors.Join(err, closeErr)
	}
	for _, l := range res.Report.Logins {
		if !l.OK {
			env.Logger.WarnContext(ctx, "login failed", "role", l.Role, "login", l.Login, "error", l.Error)
		}
	}
	env.Logger.InfoContext(ctx, "explored", "routes", len(res.Report.Routes), "states", res.Report.States,
		"stopped", res.Report.Stopped)
	if err := errors.Join(Write(ctx, env.Dir, res), closeErr); err != nil {
		return err
	}
	if res.Report.Stopped == StopBudget {
		return fmt.Errorf("explore: %d forms left without probes: %w", len(res.Report.PendingForms),
			llm.ErrBudgetExceeded)
	}
	return nil
}

// browse explores with a browser of its own, and closes it. closeErr is only of the end of the browser.
func (s *Stage) browse(ctx context.Context, target Target, deps Deps, in Input) (res *Result, closeErr, err error) {
	browser, err := newSturdy(ctx, func(ctx context.Context) (Session, error) {
		return s.opts.Launcher.Launch(ctx, target)
	}, deps.Logger)
	if err != nil {
		return nil, nil, err
	}
	deps.Browser, in.BaseURL = browser, browser.session.BaseURL()
	res, err = exploreAndRestore(ctx, deps, in)
	if t, ok := browser.session.(TimeTeller); ok {
		deps.Logger.InfoContext(ctx, "time of the browser", t.TimeSpent()...)
	}
	return res, browser.session.Close(ctx), err
}

// scope returns the input with what to visit: the forms of StageOptions.Forms, or the declared routes.
func (s *Stage) scope(env pipeline.StageEnv) (Input, error) {
	if s.opts.Forms != nil {
		patterns, addresses, err := s.opts.Forms(env)
		if err != nil {
			return Input{}, err
		}
		return Input{Routes: addresses, Only: append([]string{}, patterns...), Forms: true}, nil
	}
	in, err := s.declared(env)
	if err != nil {
		return Input{}, err
	}
	in.Only, err = s.only(env)
	return in, err
}

// only returns the routes of a partial regeneration: nil explores everything, an empty list only logs in.
func (s *Stage) only(env pipeline.StageEnv) ([]string, error) {
	if !s.opts.Regen {
		return nil, nil
	}
	p, err := regen.ReadPlan(env.InputPath(regen.PlanArtifact()))
	if err != nil {
		return nil, fmt.Errorf("explore: %w", err)
	}
	if p.Full {
		return nil, nil
	}
	env.Logger.Info("partial exploration", "routes", p.Routes, "previous", p.Previous)
	return append([]string{}, p.Routes...), nil
}

// loadRoles reads users.json and keeps the first user of each role.
func loadRoles(path string) ([]Role, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("explore: read users: %w", err)
	}
	var users []seed.UserRecord
	if err := json.Unmarshal(data, &users); err != nil {
		return nil, fmt.Errorf("explore: decode users: %w", err)
	}
	return rolesOf(users), nil
}

// rolesOf keeps the first user of each role.
func rolesOf(users []seed.UserRecord) []Role {
	var roles []Role
	seen := map[string]bool{}
	for _, u := range users {
		if !seen[u.Role] {
			seen[u.Role] = true
			roles = append(roles, Role{Name: u.Role, Login: u.Login, Password: u.Password, Page: u.Page})
		}
	}
	return roles
}

// Write saves a result in dir: model-input.json, report.json, the evidence folder and
// evidence-index.json with the hash of every screenshot.
func Write(ctx context.Context, dir string, res *Result) error {
	shots := filepath.Join(dir, EvidenceDir, "screenshots")
	network := filepath.Join(dir, EvidenceDir, "network")
	for _, d := range []string{shots, network} {
		if err := os.MkdirAll(d, 0o750); err != nil {
			return fmt.Errorf("explore: create %s: %w", d, err)
		}
	}
	idx := model.EvidenceIndex{Screenshots: map[string]string{}}
	for _, id := range sortedKeys(res.Screenshots) {
		data := res.Screenshots[id]
		if err := os.WriteFile(filepath.Join(shots, id+".png"), data, 0o600); err != nil {
			return fmt.Errorf("explore: write screenshot: %w", err)
		}
		idx.Screenshots[id] = sha256Hex(data)
	}
	for _, id := range sortedKeys(res.Network) {
		data, err := EncodeRecord(res.Network[id])
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(network, id+".json"), data, 0o600); err != nil {
			return fmt.Errorf("explore: write request: %w", err)
		}
	}
	if err := model.WriteEvidenceIndex(ctx, dir, idx); err != nil {
		return err
	}
	return errors.Join(writeJSON(filepath.Join(dir, InputFile), res.Model),
		writeJSON(filepath.Join(dir, ReportFile), res.Report),
		writeJSON(filepath.Join(dir, PendingFile), res.Report.PendingList()))
}

func writeJSON(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return fmt.Errorf("explore: encode %s: %w", filepath.Base(path), err)
	}
	if err := os.WriteFile(path, append(data, '\n'), 0o600); err != nil {
		return fmt.Errorf("explore: write %s: %w", filepath.Base(path), err)
	}
	return nil
}

// resetter saves the data of the sandbox as it is after the seed, the template data, and returns the reset that
// restores it around each destructive action and at the end (HU-EXP-04). Without data that can be saved it returns nil
// and the destructive actions are reported, not run.
func (s *Stage) resetter(ctx context.Context, sys seed.System, rc recipe.Recipe, log *slog.Logger) Resetter {
	if s.opts.Resetter != nil {
		return s.opts.Resetter
	}
	snap, err := seed.SnapshotterOf(ctx, sys, rc)
	if err == nil {
		err = snap.Snapshot(ctx)
	}
	if err != nil {
		log.WarnContext(ctx, "no database snapshot: destructive actions are not executed", "error", err)
		return nil
	}
	return snapshotReset{snap}
}

// exploreAndRestore explores and puts the template data back, however the exploration ends: what its probes wrote in
// the forms is no data of the project, and the package would carry it to the client.
func exploreAndRestore(ctx context.Context, deps Deps, in Input) (*Result, error) {
	res, err := New(deps).Explore(ctx, in)
	if deps.Resetter == nil {
		deps.Logger.WarnContext(ctx, "the data written by the exploration stays in the system")
		return res, err
	}
	if rerr := deps.Resetter.Reset(context.WithoutCancel(ctx)); rerr != nil {
		deps.Logger.WarnContext(ctx, "the data written by the exploration was not removed", "error", rerr)
	}
	return res, err
}

// snapshotReset restores the snapshot taken when the stage started.
type snapshotReset struct{ snap dbclone.Snapshotter }

func (r snapshotReset) Reset(ctx context.Context) error {
	if err := r.snap.Restore(ctx); err != nil {
		return fmt.Errorf("explore: %w", err)
	}
	return nil
}
