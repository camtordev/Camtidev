package llm_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/camtidev/internal/llm"
	"github.com/camtordev/camtidev/internal/llm/llmtest"
)

// TestLLM04_1_RateLimitThenSuccess verifies T-LLM-04.1 (CA-LLM-04.1): 429, 429, success gives success
// after 3 attempts with growing waits.
func TestLLM04_1_RateLimitThenSuccess(t *testing.T) {
	r := newRig(t, llm.Config{Retry: llm.RetryPolicy{MaxAttempts: 5, BaseDelay: time.Second}})
	r.provider.On("s", "q", llmtest.Status(http.StatusTooManyRequests),
		llmtest.Status(http.StatusTooManyRequests), llmtest.Text("done"))

	resp, err := r.gw.Complete(context.Background(), userRequest("explore", "s", "q"))
	require.NoError(t, err)
	assert.Equal(t, "done", resp.Text)
	assert.Len(t, r.provider.Calls(), 3)
	waits := r.sleeper.Waits()
	require.Len(t, waits, 2)
	assert.Equal(t, 1250*time.Millisecond, waits[0])
	assert.Equal(t, 2500*time.Millisecond, waits[1])
	assert.Greater(t, waits[1], waits[0])
}

// TestLLM04_2_TimeoutRetried verifies T-LLM-04.2 (CA-LLM-04.2): an answer slower than the attempt
// timeout is retried and the retry is logged.
func TestLLM04_2_TimeoutRetried(t *testing.T) {
	r := newRig(t, llm.Config{Retry: llm.RetryPolicy{MaxAttempts: 3, AttemptTimeout: 30 * time.Second}})
	r.provider.On("s", "q", llmtest.Text("late").WithDelay(time.Minute), llmtest.Text("fast"))

	type outcome struct {
		resp llm.Response
		err  error
	}
	done := make(chan outcome, 1)
	go func() {
		resp, err := r.gw.Complete(context.Background(), userRequest("explore", "s", "q"))
		done <- outcome{resp, err}
	}()
	r.clock.BlockUntil(2) // attempt timeout and provider delay are both waiting
	r.clock.Advance(30 * time.Second)
	got := <-done

	require.NoError(t, got.err)
	assert.Equal(t, "fast", got.resp.Text)
	assert.Len(t, r.provider.Calls(), 2)
	assert.Len(t, r.sleeper.Waits(), 1)
	assert.Contains(t, r.logs.String(), `"msg":"llm retry"`)
	assert.Contains(t, r.logs.String(), "timed out")
}

// TestLLM04_3_AlwaysUnavailable verifies T-LLM-04.3 (CA-LLM-04.3): always 503 gives an error naming
// provider, cause and attempts.
func TestLLM04_3_AlwaysUnavailable(t *testing.T) {
	r := newRig(t, llm.Config{Retry: llm.RetryPolicy{MaxAttempts: 4}})
	r.provider.On("s", "q", llmtest.Status(http.StatusServiceUnavailable))

	_, err := r.gw.Complete(context.Background(), userRequest("explore", "s", "q"))
	require.ErrorIs(t, err, llm.ErrRetriesExhausted)
	var retryErr *llm.RetryError
	require.ErrorAs(t, err, &retryErr)
	assert.Equal(t, llmtest.DefaultName, retryErr.Provider)
	assert.Equal(t, 4, retryErr.Attempts)
	var status *llm.StatusError
	require.ErrorAs(t, err, &status)
	assert.Equal(t, http.StatusServiceUnavailable, status.Code)
	assert.Contains(t, err.Error(), "provider fake")
	assert.Contains(t, err.Error(), "4 attempts")
	assert.Contains(t, err.Error(), "503")
	assert.Len(t, r.provider.Calls(), 4)
}

// TestLLM04_PermanentNotRetried checks that 4xx other than 408/429 fail at once.
func TestLLM04_PermanentNotRetried(t *testing.T) {
	r := newRig(t, llm.Config{})
	r.provider.On("s", "q", llmtest.Status(http.StatusBadRequest))
	_, err := r.gw.Complete(context.Background(), userRequest("explore", "s", "q"))
	require.Error(t, err)
	assert.NotErrorIs(t, err, llm.ErrRetriesExhausted)
	assert.Len(t, r.provider.Calls(), 1)
}
