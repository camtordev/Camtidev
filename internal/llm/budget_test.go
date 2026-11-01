package llm_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/camtidev/internal/llm"
	"github.com/camtordev/camtidev/internal/llm/llmtest"
)

// TestLLM03_2_ExactSum verifies T-LLM-03.2 (CA-LLM-03.2): input and output tokens are summed exactly,
// and every call is reported with stage, session, provider, model and tokens (CA-OBS-01.1).
func TestLLM03_2_ExactSum(t *testing.T) {
	r := newRig(t, llm.Config{FastModel: "fast-model"})
	r.provider.On("s", "a", llmtest.Text("1").WithUsage(10, 5))
	r.provider.On("s", "b", llmtest.Text("2").WithUsage(20, 7))
	r.provider.On("s", "c", llmtest.Text("3").WithUsage(100, 3))

	ctx := context.Background()
	for _, req := range []llm.Request{userRequest("explore", "s", "a"), userRequest("explore", "s", "b"),
		userRequest("model", "s", "c")} {
		req.Tier = llm.TierFast
		req.Session = "sess-1"
		_, err := r.gw.Complete(ctx, req)
		require.NoError(t, err)
	}
	run, explore := r.gw.Spent("explore")
	_, model := r.gw.Spent("model")
	assert.Equal(t, int64(145), run)
	assert.Equal(t, int64(42), explore)
	assert.Equal(t, int64(103), model)

	recs := r.recorder.Records()
	require.Len(t, recs, 3)
	assert.Equal(t, "explore", recs[0].Stage)
	assert.Equal(t, "sess-1", recs[0].Session)
	assert.Equal(t, llmtest.DefaultName, recs[0].Provider)
	assert.Equal(t, "fast-model", recs[0].Model)
	assert.Equal(t, int64(10), recs[0].InputTokens)
	assert.Equal(t, int64(5), recs[0].OutputTokens)
	assert.Equal(t, epoch, recs[0].Time)
}

// TestLLM03_StageBudget cuts a stage whose own budget is spent while other stages keep working.
func TestLLM03_StageBudget(t *testing.T) {
	r := newRig(t, llm.Config{Budget: llm.Budget{StageTokens: map[string]int64{"explore": 10}}})
	r.provider.On("s", "a", llmtest.Text("1").WithUsage(8, 4))
	ctx := context.Background()

	_, err := r.gw.Complete(ctx, userRequest("explore", "s", "a"))
	require.NoError(t, err)
	_, err = r.gw.Complete(ctx, userRequest("explore", "s", "a"))
	var budgetErr *llm.BudgetError
	require.ErrorAs(t, err, &budgetErr)
	assert.Equal(t, llm.BudgetScopeStage, budgetErr.Scope)
	assert.Equal(t, "explore", budgetErr.Stage)
	_, err = r.gw.Complete(ctx, userRequest("model", "s", "a"))
	require.NoError(t, err)
}

// TestCLI01_7_TierSelection checks the tier to model mapping (D-03, CA-CLI-01.7).
func TestCLI01_7_TierSelection(t *testing.T) {
	cases := []struct {
		name, fast string
		tier       llm.Tier
		want       string
	}{
		{"fast configured", "fast-model", llm.TierFast, "fast-model"},
		{"fast missing falls back", "", llm.TierFast, "strong-model"},
		{"strong", "fast-model", llm.TierStrong, "strong-model"},
		{"empty tier is strong", "fast-model", "", "strong-model"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := newRig(t, llm.Config{FastModel: tc.fast})
			r.provider.On("s", "a", llmtest.Text("1"))
			req := userRequest("explore", "s", "a")
			req.Tier = tc.tier
			resp, err := r.gw.Complete(context.Background(), req)
			require.NoError(t, err)
			assert.Equal(t, tc.want, resp.Model)
			assert.Equal(t, tc.want, r.provider.Calls()[0].Model)
		})
	}
}
