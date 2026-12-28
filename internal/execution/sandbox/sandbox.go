package sandbox

import (
	"cmp"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/camtordev/bunji/internal/execution/recipe"
)

// Stages of a Failure.
const (
	// StagePrepare is `railpack prepare`.
	StagePrepare = "prepare"
	// StageBuild is the image build.
	StageBuild = "build"
	// StageStart is the start of the containers and the health check.
	StageStart = "start"
)

// Failure is a failed build or start, with the logs that explain it.
type Failure struct {
	// Stage is StagePrepare, StageBuild or StageStart.
	Stage string
	// Component is the component or service that failed.
	Component string
	// Log is the tail of the build output or of the container logs.
	Log string
	// Err is the cause.
	Err error
}

// Error returns the stage, component and cause.
func (f *Failure) Error() string {
	return fmt.Sprintf("%s of %s failed: %v", f.Stage, f.Component, f.Err)
}

// Unwrap returns the cause.
func (f *Failure) Unwrap() error { return f.Err }

// Target is where and how one run happens.
type Target struct {
	// Project is the compose project name.
	Project string
	// RunID is the value of the bunji.run label.
	RunID string
	// SrcDir is the isolated copy of the project.
	SrcDir string
	// WorkDir receives the generated compose files, build plans and logs.
	WorkDir string
	// Config holds the non-secret variables of config.yml.
	Config map[string]string
}

// Running is a started and healthy system.
type Running struct {
	// Compose drives its containers.
	Compose *Compose
	// URL is the base URL of the web service on the host, e.g. http://127.0.0.1:49153.
	URL string
	// Env is the generated environment of each component.
	Env map[string]Env
	// HealthPath is the path that answered when the one of the recipe did not (see homeWatch), or "".
	HealthPath string
	// Log is the end of the logs when HealthPath is UnknownPath: it says why the pages fail.
	Log string
	// SimulatorsIP is the address of the simulators on the closed network, or "".
	SimulatorsIP string
}

// Options configures New.
type Options struct {
	// Commander runs docker and railpack; nil means ExecCommander.
	Commander Commander
	// Patcher is passed to the Railpack builder; production leaves it nil.
	Patcher PlanPatcher
	// Checker checks health.
	Checker Checker
	// Random is the source of the application keys; nil means crypto/rand.
	Random io.Reader
	// Logger is the injected logger; nil discards.
	Logger *slog.Logger
	// Isolation closes the network of the sandbox and limits its containers (HU-EJE-09); nil leaves both open.
	Isolation *Isolation
}

// Sandbox builds, starts and stops recipes.
type Sandbox struct {
	cmd     Commander
	builder Builder
	checker Checker
	random  io.Reader
	log     *slog.Logger
	iso     *Isolation

	toolsOnce sync.Once
	toolsErr  error
}

// New returns a Sandbox.
func New(opts Options) *Sandbox {
	if opts.Commander == nil {
		opts.Commander = ExecCommander{}
	}
	if opts.Random == nil {
		opts.Random = rand.Reader
	}
	if opts.Logger == nil {
		opts.Logger = slog.New(slog.DiscardHandler)
	}
	return &Sandbox{cmd: opts.Commander, builder: Builder{Commander: opts.Commander, Patcher: opts.Patcher},
		checker: opts.Checker, random: opts.Random, log: opts.Logger, iso: opts.Isolation}
}

// CheckTools verifies once that the Railpack CLI is the pinned version.
func (s *Sandbox) CheckTools(ctx context.Context) error {
	s.toolsOnce.Do(func() { s.toolsErr = s.builder.CheckVersion(ctx) })
	return s.toolsErr
}

// Build builds every component of a Railpack recipe. Build failures are *Failure; a missing or
// different Railpack CLI is ErrRailpackVersion.
func (s *Sandbox) Build(ctx context.Context, t Target, rc recipe.Recipe) error {
	if rc.Method != recipe.MethodRailpack {
		return nil
	}
	if err := s.CheckTools(ctx); err != nil {
		return err
	}
	for _, c := range rc.Components {
		s.log.InfoContext(ctx, "building component", "component", c.Name, "image", c.Image)
		out, err := s.builder.Build(ctx, BuildRequest{Dir: filepath.Join(t.SrcDir, c.Path), Image: c.Image,
			Env: c.BuildEnv, StripOrigins: c.StripOrigins, WorkDir: filepath.Join(t.WorkDir, "build", c.Name)})
		if err != nil {
			stage := StageBuild
			if errors.Is(err, ErrPrepare) {
				stage = StagePrepare
			}
			return &Failure{Stage: stage, Component: c.Name, Log: tail(out, 6000), Err: err}
		}
	}
	return nil
}

// Up starts the recipe and waits for its health check. On failure it saves the logs of every
// container in WorkDir/logs and returns a *Failure (CA-EJE-06.3); the containers stay until Down.
func (s *Sandbox) Up(ctx context.Context, t Target, rc recipe.Recipe) (*Running, error) {
	rc.Normalize()
	if s.iso != nil {
		rc = WithEntryGateway(rc)
	}
	run := &Running{Env: map[string]Env{}}
	compose, err := s.render(t, rc, run.Env)
	if err != nil {
		return nil, err
	}
	run.Compose = compose
	if err := (Leases{}).Hold(t.Project); err != nil {
		s.log.WarnContext(ctx, "another run may take this sandbox for a leftover", "error", err)
	}
	timeout := time.Duration(rc.Health.TimeoutSeconds) * time.Second
	web := rc.WebName()
	if err := s.composeUp(ctx, t, rc, run); err != nil {
		return nil, s.startFailure(ctx, t, compose, rc, err)
	}
	addr, err := compose.Port(ctx, web, rc.WebPort())
	if err != nil {
		return nil, s.startFailure(ctx, t, compose, rc, err)
	}
	run.URL = "http://" + addr
	ports := newPortWatch(compose, rc.Components)
	home := newHomeWatch(s.checker, run.URL, rc.Health.Path)
	alive := func(ctx context.Context) error {
		return cmp.Or(compose.Exited(ctx), ports.check(ctx), home.check(ctx))
	}
	var fails *homeFails
	switch err := s.checker.WaitBusy(ctx, run.URL+rc.Health.Path, timeout, alive, writing(compose, web)); {
	case errors.As(err, &fails):
		run.HealthPath = fails.Answers
		if fails.Answers == UnknownPath {
			run.Log = tail(s.SaveLogs(ctx, compose, filepath.Join(t.WorkDir, "logs"), rc.Components), 6000)
		}
		s.log.WarnContext(ctx, "the home page fails, but the application answers", "health", fails.Answers)
	case err != nil:
		return nil, s.startFailure(ctx, t, compose, rc, err)
	}
	if err := WaitReady(ctx, compose, rc.Components, web, timeout, s.checker.Clock); err != nil {
		return nil, s.startFailure(ctx, t, compose, rc, err)
	}
	if err := compose.KeepAlive(ctx, processNames(rc)...); err != nil {
		s.log.WarnContext(ctx, "containers will not restart if they fail", "error", err)
	}
	return run, nil
}

// maxShifts is how many closed networks are tried when other sandboxes have the first ones.
const maxShifts = 8

// takenNetwork is what Docker says when another network has the addresses.
const takenNetwork = "Pool overlaps with other one"

// composeUp starts the containers, on the next addresses when another run that is alive has the ones of this project.
func (s *Sandbox) composeUp(ctx context.Context, t Target, rc recipe.Recipe, run *Running) error {
	for {
		err := run.Compose.Up(ctx, rc.Health.TimeoutSeconds)
		if s.iso == nil || s.iso.Simulators == nil || rc.Method != recipe.MethodRailpack {
			return err
		}
		run.SimulatorsIP = SimulatorsAddress(t.Project, s.iso.Shift)
		if err == nil || !strings.Contains(err.Error(), takenNetwork) || s.iso.Shift >= maxShifts {
			return err
		}
		if downErr := run.Compose.Down(ctx); downErr != nil {
			return errors.Join(err, downErr)
		}
		moved := *s.iso
		moved.Shift++
		s.iso = &moved
		s.log.InfoContext(ctx, "another sandbox has the network, taking the next one", "shift", moved.Shift)
		if _, renderErr := s.render(t, rc, run.Env); renderErr != nil {
			return errors.Join(err, renderErr)
		}
	}
}

// Down removes the containers, networks and volumes of the recipe.
func (s *Sandbox) Down(ctx context.Context, t Target, rc recipe.Recipe) error {
	c, err := s.composeOf(t, rc)
	if err != nil {
		return err
	}
	if _, statErr := os.Stat(c.Files[len(c.Files)-1]); statErr != nil {
		return nil // never rendered, nothing started
	}
	defer Leases{}.Release(t.Project)
	return c.Down(ctx)
}

func (s *Sandbox) startFailure(ctx context.Context, t Target, c *Compose, rc recipe.Recipe, cause error) error {
	logs := s.SaveLogs(ctx, c, filepath.Join(t.WorkDir, "logs"), rc.Components)
	return &Failure{Stage: StageStart, Component: rc.WebName(), Log: tail(cause.Error()+"\n"+logs, 6000), Err: cause}
}

// Sizes of the logs that explain a failed start: the components of the application say why, the services around them
// hardly ever.
const (
	componentLog = 4500
	serviceLog   = 400
)

// SaveLogs writes the logs of every service of c to dir/<service>.log and returns the end of them joined, the ones of
// components last and longer: who reads only the end, as the repair agent, gets the log of the application.
func (s *Sandbox) SaveLogs(ctx context.Context, c *Compose, dir string, components []recipe.Component) string {
	services, err := c.Services(ctx)
	if err != nil {
		return err.Error()
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err.Error()
	}
	isComponent := func(name string) bool {
		return slices.ContainsFunc(components, func(x recipe.Component) bool { return x.Name == name })
	}
	var around, app strings.Builder
	for _, svc := range services {
		out, err := c.Logs(ctx, svc)
		if err != nil {
			out += "\n" + err.Error()
		}
		if werr := os.WriteFile(filepath.Join(dir, svc+".log"), []byte(out), 0o600); werr != nil {
			s.log.WarnContext(ctx, "cannot save container log", "service", svc, "error", werr)
		}
		if isComponent(svc) {
			fmt.Fprintf(&app, "--- %s ---\n%s\n", svc,
				tail(shortTraces(out), componentLog/len(components)))
			continue
		}
		fmt.Fprintf(&around, "--- %s ---\n%s\n", svc, tail(out, serviceLog))
	}
	return around.String() + app.String()
}

// writing returns whether the web component wrote in its log since the last time that it was asked: a process that
// loads a large model, as TensorFlow does, is still starting (E-120).
func writing(c *Compose, web string) func(context.Context) bool {
	seen := -1
	return func(ctx context.Context) bool {
		if c.Exited(ctx) != nil {
			return false
		}
		out, err := c.Logs(ctx, web)
		if err != nil {
			return false
		}
		grew := seen >= 0 && len(out) > seen
		seen = len(out)
		return grew
	}
}
