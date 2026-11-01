package llm_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/camtidev/internal/llm"
	"github.com/camtordev/camtidev/internal/llm/llmtest"
)

var okSchema = []byte(`{"type":"object","required":["ok"],"properties":{"ok":{"type":"boolean"}}}`)

// TestLLM02_1_InvalidThenValid verifies T-LLM-02.1 (CA-LLM-02.1): invalid JSON then valid gives 2 calls.
func TestLLM02_1_InvalidThenValid(t *testing.T) {
	r := newRig(t, llm.Config{MaxOutputAttempts: 3})
	r.provider.On("sys", "q", llmtest.InvalidJSON(), llmtest.Text("```json\n"+answerJSON+"\n```"))
	req := userRequest("analysis", "sys", "q")
	req.Schema = okSchema

	resp, err := r.gw.Complete(context.Background(), req)
	require.NoError(t, err)
	assert.Len(t, r.provider.Calls(), 2)
	assert.JSONEq(t, answerJSON, string(resp.JSON))
}

// TestLLM02_2_AlwaysInvalid verifies T-LLM-02.2 (CA-LLM-02.2): always invalid, max 3, gives 3 calls and
// a typed error without data.
func TestLLM02_2_AlwaysInvalid(t *testing.T) {
	cases := []struct {
		name  string
		reply llmtest.Reply
	}{
		{"not json", llmtest.InvalidJSON()},
		{"schema mismatch", llmtest.Text(`{"ok":"yes"}`)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := newRig(t, llm.Config{MaxOutputAttempts: 3})
			r.provider.On("sys", "q", tc.reply)
			req := userRequest("analysis", "sys", "q")
			req.Schema = okSchema

			resp, err := r.gw.Complete(context.Background(), req)
			require.ErrorIs(t, err, llm.ErrInvalidOutput)
			var outErr *llm.OutputError
			require.ErrorAs(t, err, &outErr)
			assert.Equal(t, 3, outErr.Attempts)
			assert.Len(t, r.provider.Calls(), 3)
			assert.Equal(t, llm.Response{}, resp)
		})
	}
}

// TestLLM02_InvalidSchema rejects a schema that does not compile, before any call.
func TestLLM02_InvalidSchema(t *testing.T) {
	r := newRig(t, llm.Config{})
	req := userRequest("analysis", "sys", "q")
	req.Schema = []byte(`{"type": 5}`)
	_, err := r.gw.Complete(context.Background(), req)
	require.ErrorIs(t, err, llm.ErrInvalidSchema)
	assert.Empty(t, r.provider.Calls())
}
