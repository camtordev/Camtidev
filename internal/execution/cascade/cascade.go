package cascade

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"path"
	"slices"
	"time"

	"github.com/camtordev/bunji/internal/analysis"
	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

// ErrNotStarted reports a system that the cascade could not start; it wraps the last
// *sandbox.Failure.
var ErrNotStarted = errors.New("cascade: system did not start")

// Launcher builds, starts and stops recipes; *sandbox.Sandbox implements it.
type Launcher interface {
	// Build builds the components of rc; failures are *sandbox.Failure.
	Build(ctx context.Context, t sandbox.Target, rc recipe.Recipe) error
	// Up starts rc and waits for its health check; failures are *sandbox.Failure.
	Up(ctx context.Context, t sandbox.Target, rc recipe.Recipe) (*sandbox.Running, error)
	// Down removes what Up started.
	Down(ctx context.Context, t sandbox.Target, rc recipe.Recipe) error
}

// Repairer proposes a corrected recipe from a failure (HU-EJE-03). It may only change the recipe,
// never the source of the project. The MVP has none.
type Repairer interface {
	// Repair returns the next recipe to try.
	Repair(ctx context.Context, rc recipe.Recipe, failure *sandbox.Failure) (recipe.Recipe, error)
}

// LibraryFinder finds the system packages of the libraries that an image lacks.
type LibraryFinder interface {
	// Packages returns the packages with library and with what else the files of image that need it do not find.
	Packages(ctx context.Context, image, library string) ([]string, error)
}

// Cascade holds the dependencies of the cascade.
type Cascade struct {
	// Launcher runs the recipes. Required.
	Launcher Launcher
	// Asker answers questions; nil means NonInteractive.
	Asker Asker
	// Detector reads the stack of the project; nil uses the embedded rules (HU-ANA-01).
	Detector analysis.Detector
	// Guide prepares and chooses repairs before the repair agent; nil skips it.
	Guide *Guide
	// Repairer is the repair agent; nil skips it.
	Repairer Repairer
	// Libraries finds the system packages that an image lacks; nil leaves only the known ones.
	Libraries LibraryFinder
	// Index looks in the index of Python for what the project does not say; nil leaves only what Bunji knows.
	Index PythonIndex
	// MaxRepairs limits the repair iterations.
	MaxRepairs int
	// Logger is the injected logger; nil discards.
	Logger *slog.Logger
}

// Input is one run of the cascade.
type Input struct {
	// Target is where the run happens.
	Target sandbox.Target
	// Key is the analysis key.
	Key string
	// LockHash is the current hash of the dependency files.
	LockHash string
	// Previous is a recipe saved earlier or edited by the dev; nil when there is none.
	Previous *recipe.Recipe
	// Stack is the stack found by the analysis stage; nil makes the cascade detect it itself.
	Stack *analysis.StackReport
	// CommitDate is the date of the last commit of the project; zero when it is not known.
	CommitDate time.Time
}

// Attempt records one step of the cascade.
type Attempt struct {
	Method    string `json:"method"`
	Stage     string `json:"stage,omitempty"`
	Component string `json:"component,omitempty"`
	OK        bool   `json:"ok"`
	Error     string `json:"error,omitempty"`
}

// Result is the outcome of a successful run.
type Result struct {
	// Recipe is the recipe that started the system, with the current key and lock hash.
	Recipe recipe.Recipe `json:"-"`
	// Running is the started system.
	Running *sandbox.Running `json:"-"`
	// Attempts are the steps tried, in order.
	Attempts []Attempt `json:"attempts"`
	// Questions are the questions asked in this run.
	Questions []Question `json:"questions"`
	// Reused is true when a valid recipe was used as is (CA-EJE-05.2).
	Reused bool `json:"reused"`
	// Revalidated is true when a stale recipe was checked again (CA-EJE-05.3).
	Revalidated bool `json:"revalidated"`
	// RepairIterations counts the calls to the repair agent.
	RepairIterations int `json:"repairIterations"`
	// GuidedRepairs counts the candidates of the Guide that were tried.
	GuidedRepairs int `json:"guidedRepairs"`
	// Undeclared are the background processes that could not be determined; the review shows them (CA-EJE-07.3).
	Undeclared []Undeclared `json:"undeclared"`
}

// Run starts the project: saved recipe, compose, Railpack, repair agent and assisted flow. The result
// is returned also on error, with the attempts and questions so far.
func (c Cascade) Run(ctx context.Context, in Input) (*Result, error) {
	res := &Result{}
	answers := map[string]string{}
	if in.Previous != nil {
		maps.Copy(answers, in.Previous.Answers)
		if in.Previous.Runnable() {
			done, err := c.fromPrevious(ctx, in, res)
			if done || err != nil {
				return res, err
			}
		}
	}
	rep, err := c.report(ctx, in)
	if err != nil {
		return res, fmt.Errorf("cascade: detect stack: %w", err)
	}
	if rep.ComposeFile != "" {
		if done, err := c.tryCompose(ctx, in, rep, res); done || err != nil {
			return res, err
		}
	}
	rc, err := draftRailpack(rep, in.Target.Project)
	if err != nil {
		return res, err
	}
	generatePrismaClient(&rc, in.Target.SrcDir)
	configurePHP(&rc, in.Target.SrcDir)
	servePHP(ctx, &rc, in.Target.SrcDir)
	installIncludedRequirements(&rc, in.Target.SrcDir)
	unknown := configurePython(&rc, in)
	if unknown = c.installFound(ctx, &rc, in.Target.SrcDir, unknown); len(unknown) > 0 {
		c.logger().WarnContext(ctx, "modules of no known package, not installed", "modules", unknown)
	}
	configureJava(&rc, in.Target.SrcDir)
	configureNode(&rc, in)
	configurePublicKeys(&rc, in.Target.SrcDir)
	configureRuby(&rc, in)
	configureGo(&rc)
	c.useRailsSecrets(ctx, &rc, in.Target.SrcDir)
	res.Undeclared = rep.Background.Undeclared
	rc.Answers = answers
	if err := c.reapply(ctx, &rc, rep, in, res); err != nil {
		return res, err
	}
	c.fillRequired(ctx, &rc, rep, in.Target)
	return res, c.railpack(ctx, in, rc, res)
}

// fromPrevious uses a saved recipe. A valid one is used as is and its failure is final, so the edits
// of the dev are respected (CA-EJE-05.4); a stale one is revalidated and, if it fails, the cascade
// goes on (CA-EJE-05.3).
func (c Cascade) fromPrevious(ctx context.Context, in Input, res *Result) (bool, error) {
	rc := in.Previous.Clone()
	c.nameFrameworks(ctx, in, &rc)
	stale := recipe.Check(rc, in.LockHash) != nil
	method := "recipe"
	if stale {
		method = "revalidate"
		res.Revalidated = true
		c.logger().InfoContext(ctx, "recipe is stale, revalidating", "saved", rc.LockHash, "current", in.LockHash)
	} else {
		res.Reused = true
	}
	err := c.start(ctx, in, rc, method, res)
	if err == nil {
		return true, nil
	}
	if errors.Is(err, ErrMachine) {
		return true, err
	}
	if !stale {
		return true, fmt.Errorf("%w: saved recipe: %w", ErrNotStarted, err)
	}
	return false, nil
}

// nameFrameworks completes the components of a saved recipe that name no framework, as one written by hand may do: the
// seed and the introspection of the routes depend on it. What the recipe says is never changed.
func (c Cascade) nameFrameworks(ctx context.Context, in Input, rc *recipe.Recipe) {
	if !slices.ContainsFunc(rc.Components, func(x recipe.Component) bool { return x.Framework == "" }) {
		return
	}
	rep, err := c.report(ctx, in)
	if err != nil {
		c.logger().WarnContext(ctx, "frameworks of the recipe not detected", "error", err)
		return
	}
	for i := range rc.Components {
		for _, found := range rep.Components {
			if rc.Components[i].Framework == "" && path.Clean(rc.Components[i].Path) == path.Clean(found.Path) {
				rc.Components[i].Framework = found.Framework
			}
		}
	}
}

// tryCompose starts the compose file of the project; a failure is recorded and the cascade goes on (CA-EJE-01.3),
// unless the machine failed: Railpack would fail the same way.
func (c Cascade) tryCompose(ctx context.Context, in Input, rep Report, res *Result) (bool, error) {
	rc, err := composeRecipe(in.Target.SrcDir, rep)
	if err != nil {
		res.Attempts = append(res.Attempts, Attempt{Method: string(recipe.MethodCompose), Error: err.Error()})
		c.logger().WarnContext(ctx, "compose file not usable", "error", err)
		return false, nil
	}
	if err := c.start(ctx, in, rc, string(recipe.MethodCompose), res); err != nil {
		if errors.Is(err, ErrMachine) {
			return false, err
		}
		c.logger().WarnContext(ctx, "compose failed, trying Railpack", "error", err)
		return false, nil
	}
	return true, nil
}

// start builds and starts rc. On success it fills res; on failure it stops what started.
func (c Cascade) start(ctx context.Context, in Input, rc recipe.Recipe, method string, res *Result) error {
	rc = rc.Clone()
	withoutForeign(&rc, in.Target.SrcDir)
	written, err := c.writeEnvFiles(ctx, rc, in.Target)
	if err == nil {
		err = c.build(ctx, in.Target, rc)
	}
	var run *sandbox.Running
	if err == nil {
		run, err = c.Launcher.Up(ctx, in.Target, rc)
	}
	err = onMachine(err)
	attempt := Attempt{Method: method, OK: err == nil}
	if err != nil {
		attempt.Error = err.Error()
		var f *sandbox.Failure
		if errors.As(err, &f) {
			attempt.Stage, attempt.Component = f.Stage, f.Component
			c.logger().WarnContext(ctx, "attempt failed", "method", method, "stage", f.Stage, "component", f.Component,
				"cause", errorLine(f.Log))
		}
		res.Attempts = append(res.Attempts, attempt)
		if derr := c.Launcher.Down(ctx, in.Target, rc); derr != nil {
			c.logger().WarnContext(ctx, "cleanup after failure", "error", derr)
		}
		if derr := removeEnvFiles(in.Target, written); derr != nil {
			c.logger().WarnContext(ctx, "environment files not removed", "error", derr)
		}
		return err
	}
	res.Attempts = append(res.Attempts, attempt)
	if run.HealthPath != "" {
		rc.Health.Path = run.HealthPath
	}
	rc.Key, rc.LockHash = in.Key, in.LockHash
	rc.Normalize()
	res.Recipe, res.Running = rc, run
	return nil
}

func (c Cascade) logger() *slog.Logger {
	if c.Logger == nil {
		return slog.New(slog.DiscardHandler)
	}
	return c.Logger
}

func (c Cascade) asker() Asker {
	if c.Asker == nil {
		return NonInteractive{}
	}
	return c.Asker
}

// detect reads the stack with the injected Detector, or the embedded rules when there is none.
func (c Cascade) detect(ctx context.Context, dir string) (Report, error) {
	if c.Detector == nil {
		return Detect(dir)
	}
	return detectWith(ctx, c.Detector, dir)
}

// report is the stack of the run: the one the analysis stage found, or a fresh detection.
func (c Cascade) report(ctx context.Context, in Input) (Report, error) {
	if in.Stack != nil {
		return fromStack(in.Target.SrcDir, *in.Stack), nil
	}
	return c.detect(ctx, in.Target.SrcDir)
}
