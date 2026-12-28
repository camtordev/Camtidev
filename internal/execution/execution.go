package execution

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/camtordev/bunji/internal/execution/cascade"
	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

// Sentinel errors of the module. The CLI maps ErrNotStarted and ErrNeedsAnswer to exit code 2.
var (
	// ErrNotStarted reports a system that did not start; the logs of its containers are saved.
	ErrNotStarted = cascade.ErrNotStarted
	// ErrPython2 reports an application for Python 2, which no recipe can start; it comes with ErrNotStarted.
	ErrPython2 = cascade.ErrPython2
	// ErrMachine reports a failure of the machine (full disk, network, limit of downloads), not of the project; see
	// *MachineError.
	ErrMachine = cascade.ErrMachine
	// ErrNeedsAnswer reports a question without answer in non-interactive mode; see *QuestionError.
	ErrNeedsAnswer = cascade.ErrNeedsAnswer
	// ErrInvalidRecipe reports a recipe.yml of the dev that does not satisfy the schema.
	ErrInvalidRecipe = recipe.ErrInvalid
	// ErrNotPrepared reports a Start without a successful Prepare of the same project.
	ErrNotPrepared = errors.New("execution: project not prepared")
)

// Question is a question of the assisted flow.
type Question = cascade.Question

// QuestionError carries an unanswered question.
type QuestionError = cascade.QuestionError

// MachineError is a failure of the machine, with the line of the log that shows it.
type MachineError = cascade.MachineError

// Asker answers questions of the assisted flow.
type Asker = cascade.Asker

// Repairer is the repair agent (HU-EJE-03), nil in the MVP.
type Repairer = cascade.Repairer

// Guide prepares the repairs of a failure and decides which one to try, with or without a model.
type Guide = cascade.Guide

// Project is one project to run.
type Project struct {
	// Key is the analysis key.
	Key string
	// SrcDir is the isolated copy of the project.
	SrcDir string
	// WorkDir receives the recipe, the report, generated files and logs.
	WorkDir string
	// StackPath is the stack.json of the analysis stage; empty, or a missing file, makes the cascade detect the
	// stack itself.
	StackPath string
	// CommitDate is the date of the last commit of the project, for the versions of its packages; zero when unknown.
	CommitDate time.Time
	// RecipePath is a recipe edited or saved by the dev; empty means SrcDir/.bunji/recipe.yml.
	RecipePath string
	// Env holds the non-secret variables of config.yml.
	Env map[string]string
	// Asker answers questions; nil means non-interactive.
	Asker Asker
}

// Plan is the result of Prepare.
type Plan struct {
	// Recipe is the recipe that started the system.
	Recipe recipe.Recipe
	// Report has the attempts and questions of the cascade.
	Report *cascade.Result
	// project is the prepared project.
	project Project
}

// Runner starts systems in the sandbox.
type Runner interface {
	// Prepare resolves the recipe of p with the cascade and verifies it by starting the system.
	Prepare(ctx context.Context, p Project) (*Plan, error)
	// Start returns the running system of a plan.
	Start(ctx context.Context, plan *Plan) (*System, error)
	// Stop removes the containers, networks and volumes of sys.
	Stop(ctx context.Context, sys *System) error
}

// Deps are the dependencies of New.
type Deps struct {
	// Commander runs docker and railpack; nil means sandbox.ExecCommander.
	Commander sandbox.Commander
	// Patcher rewrites Railpack plans; production leaves it nil.
	Patcher sandbox.PlanPatcher
	// Checker checks health; its zero value uses the system clock.
	Checker sandbox.Checker
	// Guide prepares and chooses repairs before the repair agent; nil skips it.
	Guide *Guide
	// Repairer is the repair agent; nil in the MVP.
	Repairer Repairer
	// MaxRepairs limits the repair iterations.
	MaxRepairs int
	// TickClock times the scheduler of the system (D-05); nil uses the real clock.
	TickClock sandbox.TickClock
	// Isolation closes the network of the sandbox and limits its containers; nil leaves them open (HU-EJE-09).
	Isolation *sandbox.Isolation
	// Logger is the injected logger; nil discards.
	Logger *slog.Logger
}

// New returns the Runner backed by Docker.
func New(deps Deps) *Engine {
	if deps.Logger == nil {
		deps.Logger = slog.New(slog.DiscardHandler)
	}
	if deps.Commander == nil {
		deps.Commander = sandbox.ExecCommander{}
	}
	sb := sandbox.New(sandbox.Options{Commander: deps.Commander, Patcher: deps.Patcher, Checker: deps.Checker,
		Logger: deps.Logger, Isolation: deps.Isolation})
	return &Engine{deps: deps, sandbox: sb, running: map[string]*System{}}
}
