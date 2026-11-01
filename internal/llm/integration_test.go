//go:build integration

package llm_test

import (
	"context"
	"net/http"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/camtidev/internal/llm"
	"github.com/camtordev/camtidev/internal/llm/llmtest"
)

// TestLLM01_2_LocalOpenAICompatible verifies T-LLM-01.2 (CA-LLM-01.2): a local OpenAI-compatible
// server, without API key, answers through the same gateway.
func TestLLM01_2_LocalOpenAICompatible(t *testing.T) {
	var seen atomic.Value
	srv := openAIServer(t, http.StatusOK, &seen)
	defer srv.Close()
	gw, err := llm.New(llm.Config{Provider: llm.ProviderOpenAI, Model: "local-model", BaseURL: srv.URL + "/v1"},
		llm.Deps{LookupEnv: noEnv, Clock: llmtest.NewClock(epoch), Sleeper: &llmtest.Sleeper{}})
	require.NoError(t, err)

	resp, err := gw.Complete(context.Background(), userRequest("analysis", "s", "q"))
	require.NoError(t, err)
	assert.Equal(t, answerJSON, resp.Text)
	assert.Contains(t, seen.Load().(string), `"model":"local-model"`)
}

// TestLLM03_1_BudgetCut verifies T-LLM-03.1 (CA-LLM-03.1): with a budget of 100 tokens the call after
// the budget is reached is cut, names the stage and matches ErrBudgetExceeded, which the CLI maps to
// exit code 3.
func TestLLM03_1_BudgetCut(t *testing.T) {
	var seen atomic.Value
	var calls atomic.Int32
	inner := openAIServer(t, http.StatusOK, &seen) // 18 tokens per call
	defer inner.Close()
	counting := &countingTransport{next: http.DefaultTransport, calls: &calls}
	gw, err := llm.New(llm.Config{Provider: llm.ProviderOpenAI, Model: "m", BaseURL: inner.URL + "/v1",
		Budget: llm.Budget{RunTokens: 100}},
		llm.Deps{LookupEnv: noEnv, HTTPClient: &http.Client{Transport: counting},
			Clock: llmtest.NewClock(epoch), Sleeper: &llmtest.Sleeper{}})
	require.NoError(t, err)

	ctx := context.Background()
	var cut error
	for i := 0; i < 10 && cut == nil; i++ {
		_, cut = gw.Complete(ctx, userRequest("explore", "s", "q"))
	}
	require.ErrorIs(t, cut, llm.ErrBudgetExceeded)
	var budgetErr *llm.BudgetError
	require.ErrorAs(t, cut, &budgetErr)
	assert.Equal(t, "explore", budgetErr.Stage)
	assert.Contains(t, cut.Error(), `"explore"`)
	assert.Equal(t, int32(6), calls.Load()) // 6*18 = 108 >= 100; the 7th call never reaches the server
	run, _ := gw.Spent("explore")
	assert.Equal(t, int64(108), run)
}

type countingTransport struct {
	next  http.RoundTripper
	calls *atomic.Int32
}

func (c *countingTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	c.calls.Add(1)
	return c.next.RoundTrip(r)
}
