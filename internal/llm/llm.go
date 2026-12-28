package llm

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/camtordev/bunji/internal/telemetry"
)

// Gateway is the single entry point to the language model used by every module (CA-LLM-01.1).
type Gateway interface {
	// Complete sends one request and returns the normalized response. When the request has a
	// schema, the response JSON is guaranteed to be valid against it; otherwise an error wrapping
	// [ErrInvalidOutput] is returned and no data is (CA-LLM-02.2).
	Complete(ctx context.Context, req Request) (Response, error)
}

// Provider is one wire protocol to a model vendor. The gateway owns retries, budget, schema
// validation and usage reporting; a provider only performs one call and normalizes its result.
type Provider interface {
	// Name identifies the provider in errors and usage records (CA-LLM-04.3, CA-CLI-01.2).
	Name() string
	// Call performs exactly one request, without retries. HTTP failures are returned as
	// [*StatusError] so the gateway can classify them.
	Call(ctx context.Context, call Call) (Result, error)
}

// UsageRecorder receives one record per provider call (CA-OBS-01.1). It is implemented by telemetry.
type UsageRecorder interface {
	// Record stores one usage record.
	Record(ctx context.Context, rec telemetry.UsageRecord) error
}

// Role is the author of a conversation message.
type Role string

// Message roles.
const (
	RoleUser      Role = "user"
	RoleAssistant Role = "assistant"
)

// Tier selects the model for a call (D-03). The zero value is [TierStrong].
type Tier string

// Model tiers: fast uses Config.FastModel, falling back to Config.Model (CA-CLI-01.7); strong uses Config.Model.
const (
	TierStrong Tier = "strong"
	TierFast   Tier = "fast"
)

// Message is one turn of the conversation sent to the model.
type Message struct {
	Role    Role   `json:"role"`
	Content string `json:"content"`
}

// Request is what a module asks the gateway for.
type Request struct {
	// Stage names the pipeline stage; it keys the stage budget and usage records.
	Stage string
	// Session is the client session for agent calls (CA-OBS-01.2); empty during generation.
	Session string
	// Tier picks the fast or strong model; empty means strong.
	Tier Tier
	// System is the system prompt.
	System string
	// Messages is the conversation; it must not be empty.
	Messages []Message
	// Schema is an optional JSON Schema the answer must satisfy (HU-LLM-02).
	Schema []byte
	// MaxTokens bounds the output; 0 uses Config.DefaultMaxTokens.
	MaxTokens int64
}

// Usage counts the tokens of one or more calls, as reported by the provider (CA-LLM-03.2).
type Usage struct {
	InputTokens  int64 `json:"inputTokens"`
	OutputTokens int64 `json:"outputTokens"`
}

// Total returns input plus output tokens.
func (u Usage) Total() int64 { return u.InputTokens + u.OutputTokens }

// Response is the normalized answer, identical in shape for every provider (T-LLM-01.1).
type Response struct {
	// Text is the raw text answered by the model.
	Text string
	// JSON is the validated JSON document when the request had a schema; nil otherwise.
	JSON json.RawMessage
	// Usage sums every provider call made to produce this response, including invalid answers.
	Usage Usage
	// Model is the model that answered.
	Model string
	// Provider is the provider name.
	Provider string
}

// Call is the provider-level request built by the gateway.
type Call struct {
	Model     string
	System    string
	Messages  []Message
	Schema    []byte
	MaxTokens int64
}

// Result is the provider-level answer.
type Result struct {
	Text  string
	Model string
	Usage Usage
}

// Clock tells the time and fires timers; tests inject a controllable one.
type Clock interface {
	// Now returns the current time.
	Now() time.Time
	// After returns a channel that receives once d has elapsed.
	After(d time.Duration) <-chan time.Time
}

// Sleeper waits between retries; tests inject one that records the waits without sleeping.
type Sleeper interface {
	// Sleep waits for d or until ctx is done.
	Sleep(ctx context.Context, d time.Duration) error
}

// Rand is the jitter source for backoff; *math/rand/v2.Rand satisfies it.
type Rand interface {
	// Float64 returns a number in [0, 1).
	Float64() float64
}

// Deps are the collaborators of the gateway. Every nil field gets a production default.
type Deps struct {
	// Provider overrides the provider built from Config.Provider (tests use llmtest).
	Provider Provider
	// HTTPClient is used by the built-in providers.
	HTTPClient *http.Client
	// LookupEnv reads the API key variable; defaults to os.LookupEnv.
	LookupEnv func(string) (string, bool)
	Clock     Clock
	Sleeper   Sleeper
	Rand      Rand
	Logger    *slog.Logger
	// Recorder receives usage records; nil disables reporting.
	Recorder UsageRecorder
}

// New builds the gateway from its configuration. It fails with [ErrInvalidConfig],
// [ErrUnknownProvider] or [ErrMissingAPIKey] (naming the variable, CA-CLI-01.6).
func New(cfg Config, deps Deps) (*Client, error) {
	cfg = cfg.withDefaults()
	if err := cfg.validate(); err != nil {
		return nil, err
	}
	deps = deps.withDefaults()
	provider := deps.Provider
	if provider == nil {
		var err error
		provider, err = newProvider(cfg, deps)
		if err != nil {
			return nil, err
		}
	}
	return &Client{
		cfg:      cfg,
		deps:     deps,
		provider: provider,
		budget:   newBudget(cfg.Budget),
		schemas:  newSchemaCache(),
	}, nil
}

func (d Deps) withDefaults() Deps {
	if d.HTTPClient == nil {
		d.HTTPClient = &http.Client{}
	}
	if d.LookupEnv == nil {
		d.LookupEnv = os.LookupEnv
	}
	if d.Clock == nil {
		d.Clock = SystemClock{}
	}
	if d.Sleeper == nil {
		d.Sleeper = ClockSleeper{Clock: d.Clock}
	}
	if d.Rand == nil {
		d.Rand = systemRand{}
	}
	if d.Logger == nil {
		d.Logger = slog.New(slog.DiscardHandler)
	}
	return d
}

func newProvider(cfg Config, deps Deps) (Provider, error) {
	key, err := apiKey(cfg, deps.LookupEnv)
	if err != nil {
		return nil, err
	}
	switch cfg.Provider {
	case ProviderAnthropic:
		return newAnthropic(cfg.BaseURL, key, deps.HTTPClient), nil
	case ProviderOpenAI:
		return newOpenAI(cfg.BaseURL, key, deps.HTTPClient), nil
	default:
		return nil, fmt.Errorf("%w: %q", ErrUnknownProvider, cfg.Provider)
	}
}

// apiKey reads the key only from the configured variable. An empty variable name means no key,
// which is valid for local OpenAI-compatible servers (CA-LLM-01.2).
func apiKey(cfg Config, lookup func(string) (string, bool)) (string, error) {
	if cfg.APIKeyEnv == "" {
		return "", nil
	}
	key, ok := lookup(cfg.APIKeyEnv)
	if (!ok || key == "") && cfg.Provider == ProviderOpenAI && IsLocal(cfg.BaseURL) {
		return "", nil // a server of the own machine asks for no key (Ollama, llama.cpp)
	}
	if !ok || key == "" {
		return "", fmt.Errorf("%w: set environment variable %s for provider %s",
			ErrMissingAPIKey, cfg.APIKeyEnv, cfg.Provider)
	}
	return key, nil
}
