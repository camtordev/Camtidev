package agent

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/camtordev/bunji/internal/llm"
	"github.com/camtordev/bunji/internal/model"
)

// Stage is the stage name of the agent calls in the LLM gateway and its usage records.
const Stage = "agent"

// DefaultMaxToolRounds bounds the tool calls of one question when Config leaves it at zero.
const DefaultMaxToolRounds = 4

// Sentinel errors of the package.
var (
	// ErrInvalidConfig reports a configuration the agent cannot work with.
	ErrInvalidConfig = errors.New("agent: invalid configuration")
	// ErrEmptyQuestion reports a question without text.
	ErrEmptyQuestion = errors.New("agent: empty question")
)

// Agent answers the questions of a client as a flow of events (ADR-020).
type Agent interface {
	// Ask answers q, calling emit for every event of the answer in order. The last event is always
	// an answer or an error event. It returns the cause of an error event, for the logs.
	Ask(ctx context.Context, q Question, emit Emit) error
}

// Emit receives one event of an answer.
type Emit func(Event)

// Translator returns the fixed messages of the agent in a language; *i18n.Catalog satisfies it.
type Translator interface {
	// T returns the message for key in lang, formatted with args.
	T(lang, key string, args ...any) string
}

// Config configures the agent.
type Config struct {
	// Role is the name of the role the client acts with; empty uses the first role of the model.
	Role string
	// Lang is the language of the fixed messages and of the model texts (descriptions, goals).
	Lang string
	// MaxToolRounds bounds the tool calls of one question; 0 uses DefaultMaxToolRounds.
	MaxToolRounds int
}

// Deps are the collaborators of the agent.
type Deps struct {
	// Model is the published model; it must not change while the agent is in use. Required.
	Model *model.Model
	// Gateway is the LLM gateway. Required.
	Gateway llm.Gateway
	// Translator gives the fixed messages. Required.
	Translator Translator
	// Logger is the injected logger; nil discards.
	Logger *slog.Logger
	// Hidden are the titles of the screens the review hid; the published model no longer has them,
	// so only their names are known (CA-AGE-05.1).
	Hidden []string
}

// Guide is the default Agent.
type Guide struct {
	cfg    Config
	deps   Deps
	roleID string
	graph  *graph
	hidden []string
	hist   *history
}

var _ Agent = (*Guide)(nil)

// New returns the Guide over a model. It fails with ErrInvalidConfig when a dependency is missing or
// the role is not in the model.
func New(cfg Config, deps Deps) (*Guide, error) {
	if deps.Model == nil || deps.Gateway == nil || deps.Translator == nil {
		return nil, fmt.Errorf("%w: model, gateway and translator are required", ErrInvalidConfig)
	}
	if cfg.MaxToolRounds <= 0 {
		cfg.MaxToolRounds = DefaultMaxToolRounds
	}
	if cfg.Lang == "" {
		cfg.Lang = "es"
	}
	if deps.Logger == nil {
		deps.Logger = slog.New(slog.DiscardHandler)
	}
	g := newGraph(deps.Model)
	role, err := g.role(cfg.Role)
	if err != nil {
		return nil, err
	}
	cfg.Role = role.Name
	return &Guide{cfg: cfg, deps: deps, roleID: role.ID, graph: g, hidden: hiddenTitles(deps.Hidden, deps.Model),
		hist: newHistory()}, nil
}
