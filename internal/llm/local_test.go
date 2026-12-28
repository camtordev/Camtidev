package llm_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/llm"
)

// openAIServer answers every chat completion with text, as Ollama does, and records whether a key came.
func localServer(t *testing.T, text string) (*httptest.Server, *string) {
	t.Helper()
	var auth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"id": "x", "object": "chat.completion", "model": "qwen3:4b",
			"choices": []map[string]any{{"index": 0, "finish_reason": "stop",
				"message": map[string]any{"role": "assistant", "content": text}}},
			"usage": map[string]any{"prompt_tokens": 10, "completion_tokens": 5, "total_tokens": 15}})
	}))
	t.Cleanup(srv.Close)
	return srv, &auth
}

// HU-LLM-01 (encargo final, tarea 8): a server of the own machine works without a key; any other address still asks
// for it.
func TestLLM01_LocalServerWithoutKey(t *testing.T) {
	srv, auth := localServer(t, `{"choice":"none"}`)
	cfg := llm.Config{Provider: llm.ProviderOpenAI, BaseURL: srv.URL + "/v1", Model: "qwen3:4b",
		APIKeyEnv: "OPENAI_API_KEY"}
	gw, err := llm.New(cfg, llm.Deps{LookupEnv: noEnv})
	require.NoError(t, err)
	resp, err := gw.Complete(context.Background(), llm.Request{Stage: "s", Messages: []llm.Message{{
		Role: llm.RoleUser, Content: "hi"}}, Schema: []byte(`{"type":"object"}`)})
	require.NoError(t, err)
	assert.JSONEq(t, `{"choice":"none"}`, string(resp.JSON))
	assert.Empty(t, *auth)

	cfg.BaseURL = "https://api.deepseek.com/v1"
	_, err = llm.New(cfg, llm.Deps{LookupEnv: noEnv})
	require.ErrorIs(t, err, llm.ErrMissingAPIKey)

	for url, local := range map[string]bool{"http://localhost:11434/v1": true, "http://127.0.0.1:8080": true,
		"http://[::1]:11434/v1": true, "http://192.168.1.5:11434/v1": false, "https://localhost.example.com": false} {
		assert.Equal(t, local, llm.IsLocal(url), url)
	}
}

// HU-LLM-01 (tarea 8): a JSON document inside a reasoning block, a code fence or a sentence is accepted.
func TestLLM02_JSONWrappedByASmallModel(t *testing.T) {
	for _, text := range []string{
		"<think>\nThe build lacks gd, so the first option.\n</think>\n\n{\"choice\":\"php-extension:gd\"}",
		"Here is my answer:\n```json\n{\"choice\":\"php-extension:gd\"}\n```\nI hope it helps.",
		"The answer is {\"choice\":\"php-extension:gd\"} because of the log.",
		"reasoning that lost its start</think>{\"choice\":\"php-extension:gd\"}",
	} {
		srv, _ := localServer(t, text)
		gw, err := llm.New(llm.Config{Provider: llm.ProviderOpenAI, BaseURL: srv.URL, Model: "m"},
			llm.Deps{LookupEnv: noEnv})
		require.NoError(t, err)
		resp, err := gw.Complete(context.Background(), llm.Request{Stage: "s", Messages: []llm.Message{{
			Role: llm.RoleUser, Content: "x"}}, Schema: []byte(`{"type":"object","required":["choice"]}`)})
		require.NoError(t, err, text)
		assert.JSONEq(t, `{"choice":"php-extension:gd"}`, string(resp.JSON), text)
	}
}

// HU-LLM-04 (tarea 8): the limit of each request is longer for a server of the own machine and can be set.
func TestLLM04_TimeoutOfALocalModel(t *testing.T) {
	local := llm.Config{Provider: llm.ProviderOpenAI, BaseURL: "http://localhost:11434/v1", Model: "m"}
	assert.Equal(t, llm.DefaultLocalAttemptTimeout, llm.EffectiveConfig(local).Retry.AttemptTimeout)
	remote := llm.Config{Provider: llm.ProviderOpenAI, BaseURL: "https://api.deepseek.com/v1", Model: "m"}
	assert.Equal(t, llm.DefaultAttemptTimeout, llm.EffectiveConfig(remote).Retry.AttemptTimeout)
	local.Retry.AttemptTimeout = 30 * time.Minute
	assert.Equal(t, 30*time.Minute, llm.EffectiveConfig(local).Retry.AttemptTimeout)
}
