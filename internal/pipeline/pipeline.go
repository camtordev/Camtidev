package pipeline

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"time"
)

// Sentinel errors of the package. Callers match them with errors.Is.
var (
	// ErrInvalidConfig reports an orchestrator configuration that cannot run.
	ErrInvalidConfig = errors.New("pipeline: invalid configuration")
	// ErrInvalidName reports an analysis key, stage name or artifact name that is not a safe path segment.
	ErrInvalidName = errors.New("pipeline: invalid name")
	// ErrStageOrder reports a stage that reads an artifact produced by a later stage of the same run.
	ErrStageOrder = errors.New("pipeline: stage order")
	// ErrMissingInput reports an input artifact that is absent or not valid; the stage was not started.
	ErrMissingInput = errors.New("pipeline: missing input artifact")
	// ErrMissingOutput reports a declared output artifact that the stage did not write.
	ErrMissingOutput = errors.New("pipeline: missing output artifact")
	// ErrStageFailed reports a stage whose execution returned an error.
	ErrStageFailed = errors.New("pipeline: stage failed")
	// ErrInvalidManifest reports a stage manifest that is absent, unreadable or does not match the stage.
	ErrInvalidManifest = errors.New("pipeline: invalid stage manifest")
	// ErrNoStatus reports a workspace without run.json.
	ErrNoStatus = errors.New("pipeline: no run status")
)

// Stage is one step of the pipeline. Implementations hold the stage logic; the orchestrator only sees this
// contract.
type Stage interface {
	// Name is the stage identifier and the name of its workspace directory, e.g. "explore".
	Name() string
	// Inputs lists the artifacts, produced by earlier stages, that the stage reads.
	Inputs() []ArtifactRef
	// Outputs lists the artifacts the stage writes in its own directory. Each one has Stage == Name().
	Outputs() []ArtifactRef
	// Run executes the stage. It starts with an empty env.Dir and must write every declared output there.
	Run(ctx context.Context, env StageEnv) error
}

// Reviver is implemented by a stage whose effect does not survive the process, such as a running system.
// When such a stage is reused on resume, the orchestrator calls Revive before the first later stage that
// really runs. If Revive fails, the stage runs again from a clean directory.
type Reviver interface {
	// Revive restores the effect of the stage from its saved artifacts.
	Revive(ctx context.Context, env StageEnv) error
}

// Refresher is implemented by a stage that also reads a file the dev edits outside the pipeline, such as
// the review decisions (HU-REG-03). When Refresh is true the stage runs on every run instead of being reused;
// the stages after it are still reused when its outputs did not change.
type Refresher interface {
	// Refresh reports whether the stage must run even with valid artifacts.
	Refresh() bool
}

// Standalone is implemented by a stage that reads only saved artifacts and needs no effect of an earlier
// stage, such as the running system. When Standalone is true, running the stage does not revive the reused
// stages before it: a run with nothing else to do starts nothing (HU-REG-01).
type Standalone interface {
	// Standalone reports whether the stage needs no revived stage.
	Standalone() bool
}

// EventSink receives orchestrator events, for example to print progress in the CLI (CA-CLI-05.4).
type EventSink interface {
	// Emit receives one event. It is called synchronously, in order, from the goroutine running the pipeline.
	Emit(e Event)
}

// EventFunc adapts a function to EventSink.
type EventFunc func(e Event)

// Emit calls f(e).
func (f EventFunc) Emit(e Event) { f(e) }

// Clock tells the current time. Tests inject a controllable clock.
type Clock interface {
	// Now returns the current time.
	Now() time.Time
}

// SystemClock is the Clock backed by the system time.
type SystemClock struct{}

// Now returns time.Now().
func (SystemClock) Now() time.Time { return time.Now() }

// HandlerFactory builds the slog handler that writes one stage log file. The CLI passes the telemetry
// handler that masks secrets (HU-ORQ-04).
type HandlerFactory func(w io.Writer) slog.Handler

// Config holds the dependencies of an Orchestrator.
type Config struct {
	// Workspace is where artifacts, logs and run.json live. Required.
	Workspace Workspace
	// Stages run in this order. Required, with unique names.
	Stages []Stage
	// Clock stamps run.json and events. Defaults to SystemClock.
	Clock Clock
	// Events receives progress events. Optional.
	Events EventSink
	// Logger is the injected logger; stage loggers write to it and to the stage log file. Optional.
	Logger *slog.Logger
	// LogHandler builds the handler of each stage log file. Defaults to a JSON handler.
	LogHandler HandlerFactory
	// RunID identifies the run in run.json. Defaults to a value derived from the clock.
	RunID string
}

// Orchestrator runs the stages of one analysis key.
type Orchestrator struct {
	ws         Workspace
	stages     []Stage
	clock      Clock
	events     EventSink
	logger     *slog.Logger
	logHandler HandlerFactory
	runID      string
}

// New validates cfg and returns an Orchestrator. It fails with ErrInvalidConfig, ErrInvalidName or
// ErrStageOrder.
func New(cfg Config) (*Orchestrator, error) {
	if cfg.Workspace.root == "" {
		return nil, fmt.Errorf("%w: workspace is required", ErrInvalidConfig)
	}
	if err := validateStages(cfg.Stages); err != nil {
		return nil, err
	}
	o := &Orchestrator{
		ws: cfg.Workspace, stages: cfg.Stages, clock: cfg.Clock, events: cfg.Events,
		logger: cfg.Logger, logHandler: cfg.LogHandler, runID: cfg.RunID,
	}
	if o.clock == nil {
		o.clock = SystemClock{}
	}
	if o.events == nil {
		o.events = EventFunc(func(Event) {})
	}
	if o.logger == nil {
		o.logger = slog.New(slog.DiscardHandler)
	}
	if o.logHandler == nil {
		o.logHandler = func(w io.Writer) slog.Handler { return slog.NewJSONHandler(w, nil) }
	}
	return o, nil
}

func validateStages(stages []Stage) error {
	if len(stages) == 0 {
		return fmt.Errorf("%w: at least one stage is required", ErrInvalidConfig)
	}
	position := make(map[string]int, len(stages))
	for i, s := range stages {
		if s == nil {
			return fmt.Errorf("%w: stage %d is nil", ErrInvalidConfig, i)
		}
		if err := validateStageName(s.Name()); err != nil {
			return err
		}
		if _, dup := position[s.Name()]; dup {
			return fmt.Errorf("%w: duplicate stage %q", ErrInvalidConfig, s.Name())
		}
		position[s.Name()] = i
	}
	for i, s := range stages {
		if err := validateArtifacts(s, i, position); err != nil {
			return err
		}
	}
	return nil
}

func validateArtifacts(s Stage, index int, position map[string]int) error {
	for _, out := range s.Outputs() {
		if out.Stage != s.Name() {
			return fmt.Errorf("%w: stage %q declares output %s of another stage", ErrInvalidConfig, s.Name(), out)
		}
		if err := validateArtifactRef(out); err != nil {
			return err
		}
	}
	for _, in := range s.Inputs() {
		if err := validateArtifactRef(in); err != nil {
			return err
		}
		if p, ok := position[in.Stage]; ok && p >= index {
			return fmt.Errorf("%w: stage %q reads %s, produced at or after it", ErrStageOrder, s.Name(), in)
		}
	}
	return nil
}
