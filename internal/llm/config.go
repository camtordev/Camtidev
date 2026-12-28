package llm

import (
	"fmt"
	"time"
)

// Provider names accepted in Config.Provider.
const (
	// ProviderAnthropic uses the Anthropic Messages API (CA-CLI-01.5).
	ProviderAnthropic = "anthropic"
	// ProviderOpenAI uses the OpenAI Chat Completions API, also served by compatible local servers
	// when Config.BaseURL points at them (CA-CLI-01.4, CA-LLM-01.2).
	ProviderOpenAI = "openai"
)

// Defaults applied by New when the configuration leaves a field at zero.
const (
	DefaultMaxOutputAttempts = 3
	DefaultMaxTokens         = 4096
	DefaultMaxAttempts       = 4
	DefaultBaseDelay         = time.Second
	DefaultMaxDelay          = 30 * time.Second
	DefaultAttemptTimeout    = 2 * time.Minute
)

// Config is the llm section of config.yml plus the limits of the run.
type Config struct {
	// Provider is ProviderAnthropic or ProviderOpenAI; ignored when Deps.Provider is set.
	Provider string
	// Model is the strong model (llm.model, required).
	Model string
	// FastModel is the cheap model (llm.fast_model); empty falls back to Model (CA-CLI-01.7).
	FastModel string
	// BaseURL overrides the provider endpoint, e.g. a local OpenAI-compatible server.
	BaseURL string
	// APIKeyEnv names the environment variable holding the key; the key itself is never configured.
	APIKeyEnv string
	// Agent is llm.agent: AgentAuto (the default), AgentAlways or AgentNever.
	Agent string
	// Budget limits the tokens of the run and of each stage.
	Budget Budget
	// Retry is the policy for transient provider failures.
	Retry RetryPolicy
	// MaxOutputAttempts is the total number of calls allowed to obtain schema-valid output (CA-LLM-02.1).
	MaxOutputAttempts int
	// DefaultMaxTokens bounds the output of requests that do not set MaxTokens.
	DefaultMaxTokens int64
}

// Budget limits input plus output tokens (CA-LLM-03.2). Zero means unlimited.
type Budget struct {
	// RunTokens limits the whole run.
	RunTokens int64
	// StageTokens limits each named stage.
	StageTokens map[string]int64
}

// RetryPolicy configures retries on 429, 5xx and timeouts (HU-LLM-04).
type RetryPolicy struct {
	// MaxAttempts is the total number of attempts, including the first.
	MaxAttempts int
	// BaseDelay is the wait before the second attempt; it doubles on every retry.
	BaseDelay time.Duration
	// MaxDelay caps the exponential wait before jitter.
	MaxDelay time.Duration
	// AttemptTimeout bounds each attempt; exceeding it counts as a retryable timeout (CA-LLM-04.2).
	AttemptTimeout time.Duration
}

func (c Config) withDefaults() Config {
	if c.MaxOutputAttempts <= 0 {
		c.MaxOutputAttempts = DefaultMaxOutputAttempts
	}
	if c.DefaultMaxTokens <= 0 {
		c.DefaultMaxTokens = DefaultMaxTokens
	}
	if c.Retry.MaxAttempts <= 0 {
		c.Retry.MaxAttempts = DefaultMaxAttempts
	}
	if c.Retry.BaseDelay <= 0 {
		c.Retry.BaseDelay = DefaultBaseDelay
	}
	if c.Retry.MaxDelay <= 0 {
		c.Retry.MaxDelay = DefaultMaxDelay
	}
	if c.Retry.AttemptTimeout <= 0 {
		c.Retry.AttemptTimeout = DefaultAttemptTimeout
		if IsLocal(c.BaseURL) {
			c.Retry.AttemptTimeout = DefaultLocalAttemptTimeout
		}
	}
	return c
}

func (c Config) validate() error {
	if c.Model == "" {
		return fmt.Errorf("%w: llm.model is required", ErrInvalidConfig)
	}
	if c.Agent != "" && c.Agent != AgentAuto && c.Agent != AgentAlways && c.Agent != AgentNever {
		return fmt.Errorf("%w: llm.agent is auto, always or never", ErrInvalidConfig)
	}
	if c.Budget.RunTokens < 0 {
		return fmt.Errorf("%w: negative run budget", ErrInvalidConfig)
	}
	for stage, limit := range c.Budget.StageTokens {
		if limit < 0 {
			return fmt.Errorf("%w: negative budget for stage %s", ErrInvalidConfig, stage)
		}
	}
	return nil
}

// model resolves the tier to a model name (D-03, CA-CLI-01.7).
func (c Config) model(t Tier) string {
	if t == TierFast && c.FastModel != "" {
		return c.FastModel
	}
	return c.Model
}
