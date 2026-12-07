package cli

import (
	"context"
	"errors"

	"github.com/camtordev/camtidev/internal/config"
	"github.com/camtordev/camtidev/internal/llm"
)

// LLMCheck returns the check that generate runs before any stage: it builds the gateway of the configuration
// and makes one minimal call per configured model (HU-CLI-01). A missing key, a key the provider rejects or a
// model it does not know end the command with a message that names the provider, before any stage starts. deps
// holds the injectable parts of the gateway; a zero value uses the environment and the network. Without a
// configured provider there is nothing to validate.
func LLMCheck(deps llm.Deps) func(ctx context.Context, cfg config.Config) error {
	return func(ctx context.Context, cfg config.Config) error {
		if cfg.LLM.Provider == "" {
			return nil // no provider configured: the stages that need a model are the ones that report it
		}
		client, err := llm.New(cfg.LLMConfig(), deps)
		if err == nil {
			err = client.Validate(ctx)
		}
		if err == nil {
			return nil
		}
		return llmError(cfg.LLM, err)
	}
}

// llmError gives a translated message to a failed validation. The messages never include the key.
func llmError(c config.LLM, err error) error {
	switch {
	case errors.Is(err, llm.ErrMissingAPIKey):
		return usageError(keyLLMMissingKey, err, c.APIKeyEnv)
	case errors.Is(err, llm.ErrUnauthorized):
		return usageError(keyLLMRejected, err, c.Provider)
	case errors.Is(err, llm.ErrModelNotFound):
		return usageError(keyLLMModelNotFound, err, c.Provider, modelNames(c))
	default:
		return usageError(keyLLMUnavailable, err, c.Provider)
	}
}

// modelNames lists the configured models, the fast one only when it differs.
func modelNames(c config.LLM) string {
	if c.FastModel != "" && c.FastModel != c.Model {
		return c.Model + ", " + c.FastModel
	}
	return c.Model
}
