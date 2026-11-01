package llm

import (
	"context"
	"errors"
	"net/http"

	"github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/option"
)

const openAIDefaultBaseURL = "https://api.openai.com/v1/"

// openAIProvider adapts the Chat Completions API of OpenAI and of compatible servers, local or remote
// (CA-CLI-01.4, CA-LLM-01.2).
type openAIProvider struct {
	client openai.Client
}

func newOpenAI(baseURL, key string, httpClient *http.Client) *openAIProvider {
	if baseURL == "" {
		baseURL = openAIDefaultBaseURL
	}
	// Explicit options are applied after the SDK's environment defaults, so they win over
	// OPENAI_BASE_URL and OPENAI_API_KEY: the key comes only from Config.APIKeyEnv.
	client := openai.NewClient(
		option.WithHTTPClient(httpClient),
		option.WithMaxRetries(0),
		option.WithBaseURL(baseURL),
		option.WithAPIKey(key),
	)
	return &openAIProvider{client: client}
}

// Name implements Provider.
func (p *openAIProvider) Name() string { return ProviderOpenAI }

// Call implements Provider.
func (p *openAIProvider) Call(ctx context.Context, call Call) (Result, error) {
	msgs := make([]openai.ChatCompletionMessageParamUnion, 0, len(call.Messages)+1)
	if system := systemPrompt(call); system != "" {
		msgs = append(msgs, openai.SystemMessage(system))
	}
	for _, m := range call.Messages {
		if m.Role == RoleAssistant {
			msgs = append(msgs, openai.AssistantMessage(m.Content))
			continue
		}
		msgs = append(msgs, openai.UserMessage(m.Content))
	}
	params := openai.ChatCompletionNewParams{
		Model:               call.Model,
		Messages:            msgs,
		MaxCompletionTokens: openai.Int(call.MaxTokens),
	}
	completion, err := p.client.Chat.Completions.New(ctx, params)
	if err != nil {
		return Result{}, openAIError(err)
	}
	if len(completion.Choices) == 0 || completion.Choices[0].Message.Content == "" {
		return Result{}, ErrEmptyResponse
	}
	return Result{
		Text:  completion.Choices[0].Message.Content,
		Model: completion.Model,
		Usage: Usage{
			InputTokens:  completion.Usage.PromptTokens,
			OutputTokens: completion.Usage.CompletionTokens,
		},
	}, nil
}

func openAIError(err error) error {
	var apiErr *openai.Error
	if errors.As(err, &apiErr) {
		return &StatusError{Provider: ProviderOpenAI, Code: apiErr.StatusCode, Message: truncate(apiErr.RawJSON())}
	}
	return err
}
