package explore

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"

	"github.com/camtordev/bunji/internal/analysis"
	"github.com/camtordev/bunji/internal/dbclone"
	"github.com/camtordev/bunji/internal/execution"
	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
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

// usersArtifact is users.json of the seed stage, with the credentials of the test users.
func usersArtifact() pipeline.ArtifactRef {
	return pipeline.ArtifactRef{Stage: seed.StageName, Name: seed.UsersFile, FormatVersion: 1}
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
	// Regen reads regen/plan.json: a partial plan explores only the routes of the affected screens (HU-REG-02).
	Regen bool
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
	in := []pipeline.ArtifactRef{execution.SystemArtifact(), execution.RecipeArtifact(), usersArtifact()}
	if s.opts.Regen {
		in = append(in, regen.PlanArtifact())
	}
	return append(in, s.opts.RouteFacts...)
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
	roles, err := loadRoles(env.InputPath(usersArtifact()))
	if err != nil {
		return err
	}
	declared, patterns, err := s.declared(env)
	if err != nil {
		return err
	}
	only, err := s.only(env)
	if err != nil {
		return err
	}
	session, err := s.opts.Launcher.Launch(ctx, TargetOf(sys, rc))
	if err != nil {
		return err
	}
	deps := Deps{Browser: session, Clock: s.opts.Clock, Logger: env.Logger, LLM: s.opts.LLM,
		Resetter: s.resetter(ctx, sys, rc, env.Logger)}
	res, runErr := New(deps).Explore(ctx, Input{
		AnalysisKey: env.Workspace.AnalysisKey(), BaseURL: session.BaseURL(), Roles: roles,
		Exclude: s.opts.Exclude, Limits: s.opts.Limits, Granularity: s.opts.Granularity, Routes: declared,
		Patterns: patterns,
		Only:     only, Language: s.opts.Language})
	closeErr := session.Close(ctx)
	if runErr != nil {
		return errors.Join(runErr, closeErr)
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

// TargetOf returns where the browser finds the system: the host URL, the network of its
// sandbox (the default one of its compose project unless it is isolated) and the web service by name with its
// container port.
func TargetOf(sys *execution.System, rc recipe.Recipe) Target {
	port := 0
	if rc.Compose != nil {
		port = rc.Compose.Port
	} else if rc.Gateway != nil && sys.Web == recipe.GatewayName {
		port = rc.Gateway.Port
	} else if c, ok := rc.Component(sys.Web); ok {
		port = c.Port
	}
	network := sys.Network
	if network == "" {
		network = sys.Project + "_default"
	}
	t := Target{HostURL: sys.URL, Network: network}
	if sys.Network != "" { // the closed network cannot publish the DevTools port of the browser
		t.Entry = sys.Project + "_" + sandbox.NetworkEdge
		// A closed sandbox always has its entry point, the gateway, on the entry network too (D-18).
		t.Proxy = "http://" + recipe.GatewayName + ":" + strconv.Itoa(sandbox.GatewayPort)
	}
	if port > 0 {
		t.InternalURL = "http://" + sys.Web + ":" + strconv.Itoa(port)
	}
	return t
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
	var roles []Role
	seen := map[string]bool{}
	for _, u := range users {
		if !seen[u.Role] {
			seen[u.Role] = true
			roles = append(roles, Role{Name: u.Role, Login: u.Login, Password: u.Password})
		}
	}
	return roles, nil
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

// resetter saves the sandbox database as it is after the seed, the template data, and returns the
// reset that restores it around each destructive action (HU-EXP-04). Without a database, or with an
// engine that has no snapshot, it returns nil and the destructive actions are reported, not run.
func (s *Stage) resetter(ctx context.Context, sys seed.System, rc recipe.Recipe, log *slog.Logger) Resetter {
	if s.opts.Resetter != nil {
		return s.opts.Resetter
	}
	db := seed.DatabaseOf(rc)
	if db == nil {
		log.InfoContext(ctx, "no database: destructive actions are not executed")
		return nil
	}
	snap, err := seed.Snapshotter(sys, *db)
	if err == nil {
		err = snap.Snapshot(ctx)
	}
	if err != nil {
		log.WarnContext(ctx, "no database snapshot: destructive actions are not executed", "error", err)
		return nil
	}
	return snapshotReset{snap}
}

// snapshotReset restores the snapshot taken when the stage started.
type snapshotReset struct{ snap dbclone.Snapshotter }

func (r snapshotReset) Reset(ctx context.Context) error {
	if err := r.snap.Restore(ctx); err != nil {
		return fmt.Errorf("explore: %w", err)
	}
	return nil
}

// declared reads the declared routes of the RouteFacts: the ones to visit and the ones with a parameter.
func (s *Stage) declared(env pipeline.StageEnv) (routes, patterns []string, err error) {
	var facts []analysis.Fact
	for _, ref := range s.opts.RouteFacts {
		got, err := analysis.ReadFacts(env.InputPath(ref))
		if err != nil {
			return nil, nil, err
		}
		facts = append(facts, got...)
	}
	return analysis.DeclaredPaths(facts), analysis.DeclaredPatterns(facts), nil
}
