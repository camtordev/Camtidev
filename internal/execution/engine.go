package execution

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"

	"github.com/camtordev/bunji/internal/analysis"

	"github.com/camtordev/bunji/internal/execution/cascade"
	"github.com/camtordev/bunji/internal/execution/debian"
	"github.com/camtordev/bunji/internal/execution/pypi"
	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

// Files written in the work directory.
const (
	// ReportFile has the attempts and questions of the cascade.
	ReportFile = "report.json"
	// SystemFile describes the running system, for later stages.
	SystemFile = "system.json"
)

// Engine is the Runner backed by Docker.
type Engine struct {
	deps    Deps
	sandbox *sandbox.Sandbox

	mu      sync.Mutex
	running map[string]*System
}

var _ Runner = (*Engine)(nil)

// ProjectName returns the compose project name of an analysis key.
func ProjectName(key string) string {
	if len(key) > 16 {
		key = key[:16]
	}
	return "bunji-" + key
}

func (e *Engine) target(p Project) sandbox.Target {
	name := ProjectName(p.Key)
	return sandbox.Target{Project: name, RunID: name, SrcDir: p.SrcDir, WorkDir: p.WorkDir, Config: p.Env}
}

// Prepare runs the cascade and saves recipe.yml (CA-EJE-05.1) and report.json in the work
// directory. The verified system keeps running for Start. The Railpack CLI is checked before the
// first build.
func (e *Engine) Prepare(ctx context.Context, p Project) (*Plan, error) {
	lock, err := recipe.LockHash(p.SrcDir)
	if err != nil {
		return nil, err
	}
	previous, err := loadPrevious(p)
	if err != nil {
		return nil, err
	}
	c := cascade.Cascade{Launcher: e.sandbox, Asker: p.Asker, Guide: e.deps.Guide, Repairer: e.deps.Repairer,
		MaxRepairs: e.deps.MaxRepairs, Logger: e.deps.Logger,
		Libraries: debian.New(e.deps.Commander, ""), Index: pypi.New("")}
	in := cascade.Input{Target: e.target(p), Key: p.Key, LockHash: lock, Previous: previous,
		CommitDate: p.CommitDate}
	if rep, err := analysis.ReadStack(p.StackPath); p.StackPath != "" && err == nil {
		in.Stack = &rep
	}
	res, runErr := c.Run(ctx, in)
	if err := writeJSON(filepath.Join(p.WorkDir, ReportFile), res); err != nil {
		return nil, errors.Join(runErr, err)
	}
	if runErr != nil {
		return nil, fmt.Errorf("execution: %w", runErr)
	}
	if err := recipe.Save(filepath.Join(p.WorkDir, recipe.FileName), res.Recipe); err != nil {
		return nil, err
	}
	if err := writePendingWith(p.WorkDir, res.Recipe, res.Undeclared); err != nil {
		return nil, err
	}
	sys := newSystem(e.target(p), res.Recipe, res.Running, e.deps.Commander, e.isolated(res.Recipe))
	e.mu.Lock()
	e.running[sys.Project] = sys
	e.mu.Unlock()
	e.startScheduler(ctx, sys, res.Recipe)
	e.deps.Logger.InfoContext(ctx, "system started", "url", sys.URL, "reused", res.Reused,
		"revalidated", res.Revalidated, "questions", len(res.Questions))
	return &Plan{Recipe: res.Recipe, Report: res, project: p}, nil
}

// Start returns the system verified by Prepare, or builds and starts the plan again when it is not
// running any more. It writes system.json in the work directory.
func (e *Engine) Start(ctx context.Context, plan *Plan) (*System, error) {
	if plan == nil {
		return nil, ErrNotPrepared
	}
	t := e.target(plan.project)
	e.mu.Lock()
	sys, ok := e.running[t.Project]
	e.mu.Unlock()
	if !ok {
		if err := e.sandbox.Build(ctx, t, plan.Recipe); err != nil {
			return nil, fmt.Errorf("execution: %w: %w", ErrNotStarted, err)
		}
		run, err := e.sandbox.Up(ctx, t, plan.Recipe)
		if err != nil {
			return nil, errors.Join(fmt.Errorf("execution: %w: %w", ErrNotStarted, err),
				e.sandbox.Down(context.WithoutCancel(ctx), t, plan.Recipe))
		}
		sys = newSystem(t, plan.Recipe, run, e.deps.Commander, e.isolated(plan.Recipe))
		e.mu.Lock()
		e.running[t.Project] = sys
		e.mu.Unlock()
		e.startScheduler(ctx, sys, plan.Recipe)
	}
	if err := writeJSON(filepath.Join(plan.project.WorkDir, SystemFile), sys); err != nil {
		return nil, err
	}
	return sys, nil
}

// Stop removes the containers, networks and volumes of sys.
func (e *Engine) Stop(ctx context.Context, sys *System) error {
	if sys == nil {
		return nil
	}
	e.mu.Lock()
	delete(e.running, sys.Project)
	e.mu.Unlock()
	if sys.stopScheduler != nil {
		sys.stopScheduler()
		sys.stopScheduler = nil
	}
	if err := sys.compose(e.deps.Commander).Down(ctx); err != nil {
		return fmt.Errorf("execution: stop: %w", err)
	}
	sandbox.Leases{}.Release(sys.Project)
	return nil
}

// loadPrevious reads the recipe of the dev, if any.
func loadPrevious(p Project) (*recipe.Recipe, error) {
	path := p.RecipePath
	if path == "" {
		path = filepath.Join(p.SrcDir, ".bunji", recipe.FileName)
	}
	rc, err := recipe.Load(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("execution: %w", err)
	}
	return &rc, nil
}

func writeJSON(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return fmt.Errorf("execution: encode %s: %w", filepath.Base(path), err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return fmt.Errorf("execution: create dir: %w", err)
	}
	if err := os.WriteFile(path, append(data, '\n'), 0o600); err != nil {
		return fmt.Errorf("execution: write %s: %w", filepath.Base(path), err)
	}
	return nil
}

// Sweep removes what earlier runs left behind: containers, networks and volumes labeled bunji.run whose run is not
// running in this engine nor in another process that is alive (CA-EJE-09.3). The CLI calls it at start. It returns the
// run IDs it cleaned.
func (e *Engine) Sweep(ctx context.Context) ([]string, error) {
	e.mu.Lock()
	live := map[string]bool{}
	for _, sys := range e.running {
		live[sys.Project] = true
	}
	e.mu.Unlock()
	cleaned, err := sandbox.Sweep(ctx, e.deps.Commander, func(id string) bool {
		return live[id] || sandbox.Leases{}.HeldByOther(id)
	})
	if err != nil {
		return cleaned, fmt.Errorf("execution: %w", err)
	}
	return cleaned, nil
}

// isolated reports whether rc runs in a closed sandbox: only recipes Bunji renders itself are isolated, a project
// with its own compose file keeps its network (HU-EJE-09).
func (e *Engine) isolated(rc recipe.Recipe) bool { return e.deps.Isolation != nil && rc.Compose == nil }
