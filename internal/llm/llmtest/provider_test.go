package llmtest_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/camtidev/internal/llm"
	"github.com/camtordev/camtidev/internal/llm/llmtest"
)

func userCall(system, user string) llm.Call {
	return llm.Call{Model: "m", System: system, Messages: []llm.Message{{Role: llm.RoleUser, Content: user}}}
}

// TestLLM05_1_SamePromptSameAnswer verifies T-LLM-05.1 (CA-LLM-05.1): the same prompt 10 times gives
// 10 identical answers.
func TestLLM05_1_SamePromptSameAnswer(t *testing.T) {
	p := llmtest.NewProvider("", nil)
	p.On("sys", "hello", llmtest.Text("hi").WithUsage(3, 1))
	first, err := p.Call(context.Background(), userCall("sys", "hello"))
	require.NoError(t, err)
	for i := 0; i < 9; i++ {
		got, err := p.Call(context.Background(), userCall("sys", "hello"))
		require.NoError(t, err)
		assert.Equal(t, first, got)
	}
	assert.Len(t, p.Calls(), 10)
}

// TestLLM05_2_FailureModes verifies T-LLM-05.2 (CA-LLM-05.2): every configured failure is reproduced.
func TestLLM05_2_FailureModes(t *testing.T) {
	boom := errors.New("boom")
	cases := []struct {
		name  string
		reply llmtest.Reply
		check func(t *testing.T, res llm.Result, err error)
	}{
		{"status", llmtest.Status(http.StatusServiceUnavailable), func(t *testing.T, _ llm.Result, err error) {
			var se *llm.StatusError
			require.ErrorAs(t, err, &se)
			assert.Equal(t, http.StatusServiceUnavailable, se.Code)
		}},
		{"error", llmtest.Fail(boom), func(t *testing.T, _ llm.Result, err error) {
			require.ErrorIs(t, err, boom)
		}},
		{"invalid json", llmtest.InvalidJSON(), func(t *testing.T, res llm.Result, err error) {
			require.NoError(t, err)
			assert.False(t, json.Valid([]byte(res.Text)))
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := llmtest.NewProvider("", nil)
			p.On("s", "q", tc.reply)
			res, err := p.Call(context.Background(), userCall("s", "q"))
			tc.check(t, res, err)
		})
	}
	t.Run("delay", func(t *testing.T) {
		clock := llmtest.NewClock(time.Unix(0, 0))
		p := llmtest.NewProvider("", clock)
		p.On("s", "q", llmtest.Text("late").WithDelay(time.Minute))
		done := make(chan llm.Result, 1)
		go func() {
			res, _ := p.Call(context.Background(), userCall("s", "q"))
			done <- res
		}()
		clock.BlockUntil(1)
		select {
		case <-done:
			t.Fatal("answered before the delay elapsed")
		default:
		}
		clock.Advance(time.Minute)
		assert.Equal(t, "late", (<-done).Text)
	})
}

// TestLLM05_3_UnknownPrompt verifies T-LLM-05.3 (CA-LLM-05.3): an unknown prompt is an explicit error.
func TestLLM05_3_UnknownPrompt(t *testing.T) {
	p := llmtest.NewProvider("", nil)
	_, err := p.Call(context.Background(), userCall("s", "never recorded"))
	require.ErrorIs(t, err, llmtest.ErrUnknownPrompt)
	assert.Contains(t, err.Error(), "never recorded")
	assert.Contains(t, err.Error(), llmtest.Hash(llmtest.Prompt("s", userCall("s", "never recorded").Messages...)))
}
