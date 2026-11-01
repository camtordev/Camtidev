package llm_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/camtidev/internal/llm"
	"github.com/camtordev/camtidev/internal/llm/llmtest"
)

const answerJSON = `{"ok":true}`

// anthropicServer emulates the Anthropic Messages wire format.
func anthropicServer(t *testing.T, status int, seen *atomic.Value) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		seen.Store(r.URL.Path + "|" + r.Header.Get("X-Api-Key") + "|" + string(body))
		w.Header().Set("Content-Type", "application/json")
		if status != http.StatusOK {
			w.WriteHeader(status)
			_, _ = io.WriteString(w, `{"type":"error","error":{"type":"x","message":"simulated"}}`)
			return
		}
		_, _ = io.WriteString(w, `{"id":"msg_1","type":"message","role":"assistant","model":"m-strong",`+
			`"content":[{"type":"text","text":"{\"ok\":true}"}],"stop_reason":"end_turn",`+
			`"usage":{"input_tokens":11,"output_tokens":7}}`)
	}))
}

// openAIServer emulates the Chat Completions wire format.
func openAIServer(t *testing.T, status int, seen *atomic.Value) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		seen.Store(r.URL.Path + "|" + r.Header.Get("Authorization") + "|" + string(body))
		w.Header().Set("Content-Type", "application/json")
		if status != http.StatusOK {
			w.WriteHeader(status)
			_, _ = io.WriteString(w, `{"error":{"message":"simulated","type":"x"}}`)
			return
		}
		_, _ = io.WriteString(w, `{"id":"c1","object":"chat.completion","created":1,"model":"m-strong",`+
			`"choices":[{"index":0,"finish_reason":"stop","message":{"role":"assistant","content":"{\"ok\":true}"}}],`+
			`"usage":{"prompt_tokens":11,"completion_tokens":7,"total_tokens":18}}`)
	}))
}

func realGateway(t *testing.T, provider, url string) *llm.Client {
	t.Helper()
	gw, err := llm.New(llm.Config{
		Provider: provider, Model: "m-strong", BaseURL: url, APIKeyEnv: "TEST_LLM_KEY",
		Retry: llm.RetryPolicy{MaxAttempts: 1},
	}, llm.Deps{
		LookupEnv: envWith("TEST_LLM_KEY", "sk-test-key"),
		Clock:     llmtest.NewClock(epoch),
		Sleeper:   &llmtest.Sleeper{},
	})
	require.NoError(t, err)
	return gw
}

// TestLLM01_1_SameNormalizedResult verifies T-LLM-01.1 (CA-LLM-01.1): the same call through the
// Anthropic and OpenAI adapters, against servers emulating each wire format, gives the same result.
func TestLLM01_1_SameNormalizedResult(t *testing.T) {
	var aSeen, oSeen atomic.Value
	aSrv := anthropicServer(t, http.StatusOK, &aSeen)
	defer aSrv.Close()
	oSrv := openAIServer(t, http.StatusOK, &oSeen)
	defer oSrv.Close()

	req := userRequest("analysis", "be terse", "answer")
	req.Schema = []byte(`{"type":"object","required":["ok"],"properties":{"ok":{"type":"boolean"}}}`)
	got := map[string]llm.Response{}
	for name, url := range map[string]string{llm.ProviderAnthropic: aSrv.URL, llm.ProviderOpenAI: oSrv.URL + "/v1"} {
		resp, err := realGateway(t, name, url).Complete(context.Background(), req)
		require.NoError(t, err, name)
		assert.Equal(t, name, resp.Provider)
		resp.Provider = ""
		got[name] = resp
	}
	want := llm.Response{Text: answerJSON, JSON: json.RawMessage(answerJSON), Model: "m-strong",
		Usage: llm.Usage{InputTokens: 11, OutputTokens: 7}}
	assert.Equal(t, want, got[llm.ProviderAnthropic])
	assert.Equal(t, want, got[llm.ProviderOpenAI])

	a := aSeen.Load().(string)
	assert.True(t, strings.HasPrefix(a, "/v1/messages|sk-test-key|"), a)
	assert.Contains(t, a, `"model":"m-strong"`)
	assert.Contains(t, a, "JSON Schema")
	o := oSeen.Load().(string)
	assert.True(t, strings.HasPrefix(o, "/v1/chat/completions|Bearer sk-test-key|"), o)
	assert.Contains(t, o, `"model":"m-strong"`)
	assert.Contains(t, o, "JSON Schema")
}

// TestLLM01_ProviderErrors checks error classification of both adapters (supports T-CLI-01.2/01.3).
func TestLLM01_ProviderErrors(t *testing.T) {
	cases := []struct {
		name, provider string
		status         int
		want           error
	}{
		{"anthropic 401", llm.ProviderAnthropic, http.StatusUnauthorized, llm.ErrUnauthorized},
		{"anthropic 404", llm.ProviderAnthropic, http.StatusNotFound, llm.ErrModelNotFound},
		{"openai 401", llm.ProviderOpenAI, http.StatusUnauthorized, llm.ErrUnauthorized},
		{"openai 404", llm.ProviderOpenAI, http.StatusNotFound, llm.ErrModelNotFound},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var seen atomic.Value
			srv := anthropicServer(t, tc.status, &seen)
			if tc.provider == llm.ProviderOpenAI {
				srv = openAIServer(t, tc.status, &seen)
			}
			defer srv.Close()
			err := realGateway(t, tc.provider, srv.URL).Validate(context.Background())
			require.ErrorIs(t, err, tc.want)
			assert.Contains(t, err.Error(), tc.provider)
			assert.NotContains(t, err.Error(), "sk-test-key")
		})
	}
}

// TestLLM01_ConfigErrors checks missing key (names the variable, supports T-CLI-01.6) and bad config.
func TestLLM01_ConfigErrors(t *testing.T) {
	_, err := llm.New(llm.Config{Provider: llm.ProviderAnthropic, Model: "m", APIKeyEnv: "MY_KEY_VAR"},
		llm.Deps{LookupEnv: noEnv})
	require.ErrorIs(t, err, llm.ErrMissingAPIKey)
	assert.Contains(t, err.Error(), "MY_KEY_VAR")

	_, err = llm.New(llm.Config{Provider: "nope", Model: "m"}, llm.Deps{LookupEnv: noEnv})
	require.ErrorIs(t, err, llm.ErrUnknownProvider)

	_, err = llm.New(llm.Config{Provider: llm.ProviderOpenAI}, llm.Deps{LookupEnv: noEnv})
	require.ErrorIs(t, err, llm.ErrInvalidConfig)
}
