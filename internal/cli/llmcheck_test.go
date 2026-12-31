package cli_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/cli"
	"github.com/camtordev/bunji/internal/cli/clitest"
	"github.com/camtordev/bunji/internal/llm"
)

// providerServer emulates a provider endpoint: it answers status for every request and, on 200, a valid
// answer in the wire format of the provider. It records each request body.
type providerServer struct {
	*httptest.Server
	mu     sync.Mutex
	bodies []string
}

const anthropicOK = `{"id":"msg_1","type":"message","role":"assistant","model":"m","content":[{"type":"text",` +
	`"text":"ok"}],"stop_reason":"end_turn","usage":{"input_tokens":1,"output_tokens":1}}`

const openAIOK = `{"id":"c1","object":"chat.completion","created":1,"model":"m","choices":[{"index":0,` +
	`"finish_reason":"stop","message":{"role":"assistant","content":"ok"}}],"usage":{"prompt_tokens":1,` +
	`"completion_tokens":1,"total_tokens":2}}`

func newProviderServer(t *testing.T, status int, okBody string) *providerServer {
	t.Helper()
	p := &providerServer{}
	p.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		p.mu.Lock()
		p.bodies = append(p.bodies, string(body))
		p.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		if status == http.StatusOK {
			_, _ = io.WriteString(w, okBody)
			return
		}
		_, _ = io.WriteString(w, `{"error":{"message":"simulated","type":"x"}}`)
	}))
	t.Cleanup(p.Close)
	return p
}

func (p *providerServer) requests() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string(nil), p.bodies...)
}

// llmConfigProject returns a project whose config.yml uses provider, the model and the server of base.
func llmConfigProject(t *testing.T, provider, baseURL, keyEnv string) string {
	t.Helper()
	cfg := "version: 1\nllm:\n  provider: " + provider + "\n  model: the-model\n  base_url: " + baseURL + "\n"
	if keyEnv != "" {
		cfg += "  api_key_env: " + keyEnv + "\n"
	}
	return projectWithConfig(t, cfg)
}

func checkedHarness(t *testing.T) (*harness, *clitest.GeneratorStub) {
	t.Helper()
	stub := &clitest.GeneratorStub{Result: generated(true)}
	h := newHarness(t)
	h.deps.Generator = stub
	h.deps.CheckLLM = cli.LLMCheck(llm.Deps{})
	return h, stub
}

func TestCLI01_KeyIsValidatedBeforeAnyStage(t *testing.T) {
	t.Run("T-CLI-01.2 a rejected key names the provider and starts no stage", func(t *testing.T) {
		srv := newProviderServer(t, http.StatusUnauthorized, "")
		t.Setenv("CAMTI_TEST_KEY", "sk-test-rejected")
		root := llmConfigProject(t, llm.ProviderOpenAI, srv.URL+"/v1", "CAMTI_TEST_KEY")
		h, stub := checkedHarness(t)

		assert.Equal(t, cli.ExitUsage, h.run("generate", "--path", root))

		assert.Contains(t, h.stderr.String(), llm.ProviderOpenAI)
		assert.Empty(t, stub.Requests, "no stage may start")
		assert.NotContains(t, h.stderr.String(), "sk-test-rejected", "the key never appears in a message")
	})
	t.Run("T-CLI-01.3 an unknown model gives the same error", func(t *testing.T) {
		srv := newProviderServer(t, http.StatusNotFound, "")
		t.Setenv("CAMTI_TEST_KEY", "sk-test-ok")
		root := llmConfigProject(t, llm.ProviderAnthropic, srv.URL, "CAMTI_TEST_KEY")
		h, stub := checkedHarness(t)

		assert.Equal(t, cli.ExitUsage, h.run("generate", "--path", root))

		assert.Contains(t, h.stderr.String(), llm.ProviderAnthropic)
		assert.Contains(t, h.stderr.String(), "the-model")
		assert.Empty(t, stub.Requests)
	})
}

func TestCLI01_OpenAICompatibleServerReceivesTheModel(t *testing.T) {
	t.Run("T-CLI-01.4 the request reaches the local URL with the configured model", func(t *testing.T) {
		srv := newProviderServer(t, http.StatusOK, openAIOK)
		t.Setenv("OPENAI_API_KEY", "local-no-key") // the config default variable; a local server ignores it
		root := llmConfigProject(t, llm.ProviderOpenAI, srv.URL+"/v1", "")
		h, stub := checkedHarness(t)

		assert.Equal(t, cli.ExitOK, h.run("generate", "--path", root), h.stderr.String())

		require.NotEmpty(t, srv.requests())
		assert.True(t, strings.Contains(srv.requests()[0], `"model":"the-model"`), srv.requests()[0])
		assert.Len(t, stub.Requests, 1, "the run starts once the check passes")
	})
}

func TestCLI01_AnthropicServerIsInterpreted(t *testing.T) {
	t.Run("T-CLI-01.5 an Anthropic-format answer is read without error", func(t *testing.T) {
		srv := newProviderServer(t, http.StatusOK, anthropicOK)
		t.Setenv("CAMTI_TEST_KEY", "sk-test-ok")
		root := llmConfigProject(t, llm.ProviderAnthropic, srv.URL, "CAMTI_TEST_KEY")
		h, stub := checkedHarness(t)

		assert.Equal(t, cli.ExitOK, h.run("generate", "--path", root), h.stderr.String())

		assert.Len(t, stub.Requests, 1)
	})
}

func TestCLI01_MissingKeyNamesTheVariable(t *testing.T) {
	t.Run("T-CLI-01.6 without the variable the warning names it and the run only reads the code", func(t *testing.T) {
		srv := newProviderServer(t, http.StatusOK, anthropicOK)
		t.Setenv("CAMTI_TEST_KEY", "")
		root := llmConfigProject(t, llm.ProviderAnthropic, srv.URL, "CAMTI_TEST_KEY")
		h, stub := checkedHarness(t)

		assert.Equal(t, cli.ExitOK, h.run("generate", "--path", root), h.stderr.String())

		assert.Contains(t, h.stderr.String(), "CAMTI_TEST_KEY")
		require.Len(t, stub.Requests, 1)
		assert.True(t, stub.Requests[0].ReadOnly, "nothing is built or started")
		assert.Empty(t, srv.requests(), "nothing is sent without a key")
	})
}

func TestCLI01_WithoutCheckerTheRunStarts(t *testing.T) {
	t.Run("a CLI built without a checker does not validate (tests of other stories)", func(t *testing.T) {
		root := projectWithConfig(t, "version: 1\nllm: {provider: openai, model: m}\n")
		stub := &clitest.GeneratorStub{Result: generated(true)}
		h := newHarness(t)
		h.deps.Generator = stub

		assert.Equal(t, cli.ExitOK, h.run("generate", "--path", root), h.stderr.String())
	})
}

func TestCLI01_NoProviderNothingToValidate(t *testing.T) {
	t.Run("without llm.provider the check is skipped and the run reaches the generator", func(t *testing.T) {
		root := t.TempDir()
		h, stub := checkedHarness(t)

		assert.Equal(t, cli.ExitOK, h.run("generate", "--path", root), h.stderr.String())

		assert.Len(t, stub.Requests, 1)
	})
}
