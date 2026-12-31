package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"

	"github.com/camtordev/bunji/internal/config"
	"github.com/camtordev/bunji/internal/pipeline"
	"github.com/camtordev/bunji/internal/telemetry"

	"github.com/camtordev/bunji/internal/llm"
)

// ExitCode is a documented process exit code (CA-CLI-05.2).
type ExitCode int

// Exit codes of the documented table.
const (
	// ExitOK means success.
	ExitOK ExitCode = 0
	// ExitUsage means a usage error; it is also the code of any unclassified error.
	ExitUsage ExitCode = 1
	// ExitTargetSystem means the analyzed (target) system failed, for example it did not start.
	ExitTargetSystem ExitCode = 2
	// ExitBudgetExhausted means the token budget ran out.
	ExitBudgetExhausted ExitCode = 3
)

// Sentinel errors. Other modules wrap them with %w so ExitCodeFor can classify their errors.
var (
	// ErrUsage classifies invalid arguments, flags or commands.
	ErrUsage = errors.New("usage error")
	// ErrTargetSystem classifies failures of the analyzed system.
	ErrTargetSystem = errors.New("target system failure")
	// ErrBudgetExhausted classifies an exhausted token budget.
	ErrBudgetExhausted = errors.New("budget exhausted")
	// ErrNotImplemented is returned by commands that have no behavior yet; it maps to ExitUsage.
	ErrNotImplemented = errors.New("not implemented yet")
	// ErrNoData is returned by a source when there is no run or usage recorded yet.
	ErrNoData = errors.New("no data recorded")
)

// StatusSource provides the status of the last run (run.json).
type StatusSource interface {
	Status(ctx context.Context) (pipeline.RunStatus, error)
}

// CostSource provides the aggregated token usage.
type CostSource interface {
	Cost(ctx context.Context) (telemetry.CostReport, error)
}

// Translator resolves translated messages; *i18n.Catalog implements it.
type Translator interface {
	T(lang, key string, args ...any) string
	Has(lang string) bool
	Languages() []string
}

// Deps are the dependencies of the CLI.
type Deps struct {
	// Out receives command output (help, status, JSON).
	Out io.Writer
	// Err receives error messages.
	Err io.Writer
	// Translator translates every message. Required.
	Translator Translator
	// Lang is the language used when --lang is not given.
	Lang string
	// Status is the source of the status command; nil means no run is recorded.
	Status StatusSource
	// Cost is the source of the cost command; nil means no usage is recorded.
	Cost CostSource
	// Review is the source of the review command; nil means no run is recorded.
	Review ReviewSource
	// Packager makes the package of the last run; nil means no run is recorded.
	Packager Packager
	// ReplicaImage is the default local image of bunji-replica for the package command.
	ReplicaImage string
	// Deployer starts a package; nil uses Docker on this machine.
	Deployer Deployer
	// AdaptersDir is the folder of the adapters the user added; empty means none.
	AdaptersDir string
	// Generator runs the generate command; nil leaves generate as a "not implemented" stub.
	Generator Generator
	// Interactive tells whether Err is a terminal, so generate prints its progress (CA-CLI-05.4).
	Interactive bool
	// In is the standard input, read for the answers of the assisted flow.
	In io.Reader
	// Prompt tells whether In is a terminal, so generate may ask questions (HU-EJE-04).
	Prompt bool
	// Logger receives diagnostic logs; nil discards them.
	Logger *slog.Logger
	// Chat returns the gateway of the assistant of a brain; nil answers without a model.
	Chat func(cfg config.Config) (llm.Gateway, error)
	// CacheDir is the cache folder of the user, where the last run is; nil uses os.UserCacheDir.
	CacheDir func() (string, error)
	// CheckLLM validates the key and the models of config.yml before generate starts any stage (HU-CLI-01);
	// nil skips the check.
	CheckLLM func(ctx context.Context, cfg config.Config) error
}

// App is the bunji command line.
type App struct {
	deps   Deps
	tr     Translator
	logger *slog.Logger
}

// New returns the CLI wired with deps. Nil writers discard output.
func New(deps Deps) *App {
	if deps.Out == nil {
		deps.Out = io.Discard
	}
	if deps.Err == nil {
		deps.Err = io.Discard
	}
	if deps.In == nil {
		deps.In = strings.NewReader("")
	}
	logger := deps.Logger
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	return &App{deps: deps, tr: deps.Translator, logger: logger}
}

// Run executes the command line in args (without the program name), prints any error translated
// to Err and returns the exit code of the documented table.
func (a *App) Run(ctx context.Context, args []string) ExitCode {
	if args == nil {
		// Cobra reads os.Args when args is nil.
		args = []string{}
	}
	lang, err := a.resolveLang(args)
	if err == nil {
		root := a.newRoot(lang)
		root.SetArgs(args)
		err = root.ExecuteContext(ctx)
	}
	code := ExitCodeFor(err)
	if err != nil {
		a.logger.DebugContext(ctx, "command failed", "error", err, "exitCode", int(code))
		_, _ = fmt.Fprintln(a.deps.Err, a.tr.T(lang, keyErrorPrefix, a.message(lang, err)))
	}
	return code
}

// ExitCodeFor maps an error to its exit code. Budget exhaustion wins over a target system failure,
// which wins over a usage error; unclassified errors map to ExitUsage.
func ExitCodeFor(err error) ExitCode {
	switch {
	case err == nil:
		return ExitOK
	case errors.Is(err, ErrBudgetExhausted), errors.Is(err, llm.ErrBudgetExceeded):
		return ExitBudgetExhausted
	case errors.Is(err, ErrTargetSystem):
		return ExitTargetSystem
	default:
		return ExitUsage
	}
}
