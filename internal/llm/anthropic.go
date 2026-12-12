package llm

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/anthropics/anthropic-sdk-go"
	"github.com/anthropics/anthropic-sdk-go/option"
)

// anthropicProvider adapts the Anthropic Messages API (CA-CLI-01.5).
type anthropicProvider struct {
	client anthropic.Client
}

func newAnthropic(baseURL, key string, httpClient *http.Client) *anthropicProvider {
	opts := []option.RequestOption{
		// The key comes only from Config.APIKeyEnv: skip the SDK's own environment and profile lookup.
		option.WithoutEnvironmentDefaults(),
		option.WithHTTPClient(httpClient),
		option.WithMaxRetries(0),
		option.WithAPIKey(key),
	}
	if baseURL != "" {
		opts = append(opts, option.WithBaseURL(baseURL))
	}
	return &anthropicProvider{client: anthropic.NewClient(opts...)}
}

// Name implements Provider.
func (p *anthropicProvider) Name() string { return ProviderAnthropic }

// Call implements Provider.
func (p *anthropicProvider) Call(ctx context.Context, call Call) (Result, error) {
	params := anthropic.MessageNewParams{
		Model:     anthropic.Model(call.Model),
		MaxTokens: call.MaxTokens,
		Messages:  make([]anthropic.MessageParam, 0, len(call.Messages)),
	}
	if system := systemPrompt(call); system != "" {
		params.System = []anthropic.TextBlockParam{{Text: system}}
	}
	for _, m := range call.Messages {
		block := anthropic.NewTextBlock(m.Content)
		if m.Role == RoleAssistant {
			params.Messages = append(params.Messages, anthropic.NewAssistantMessage(block))
			continue
		}
		params.Messages = append(params.Messages, anthropic.NewUserMessage(block))
	}
	msg, err := p.client.Messages.New(ctx, params)
	if err != nil {
		return Result{}, anthropicError(err)
	}
	var text strings.Builder
	for _, block := range msg.Content {
		if block.Type == "text" {
			text.WriteString(block.Text)
		}
	}
	if text.Len() == 0 {
		return Result{}, ErrEmptyResponse
	}
	return Result{
		Text:  text.String(),
		Model: string(msg.Model),
		Usage: Usage{InputTokens: msg.Usage.InputTokens, OutputTokens: msg.Usage.OutputTokens},
	}, nil
}

func anthropicError(err error) error {
	var apiErr *anthropic.Error
	if errors.As(err, &apiErr) {
		return &StatusError{Provider: ProviderAnthropic, Code: apiErr.StatusCode, Message: truncate(apiErr.RawJSON())}
	}
	return err
}

// truncate bounds provider error bodies kept in error messages.
func truncate(s string) string {
	const maxLen = 300
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "..."
}
