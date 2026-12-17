//go:build acceptance

package explore_test

import (
	"context"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/explore/chrome/chrometest"
	"github.com/camtordev/bunji/internal/llm"
	"github.com/camtordev/bunji/internal/model"
	"github.com/camtordev/bunji/internal/seed"
)

// larAdmin explores F-LAR with its seeded admin, with g as the model when it is set.
func larAdmin(t *testing.T, g llm.Gateway) *explore.Result {
	t.Helper()
	f := start(t, "f-lar")
	users := seedUsers(t, f, []seed.Role{{Name: "admin", Users: []seed.User{{Login: "qa-admin@f-lar.test"}}}})
	ctx := longCtx(t)
	session, err := chrometest.Launcher(chromeOptions()).Launch(ctx, explore.TargetOf(f.sys, f.plan.Recipe))
	require.NoError(t, err)
	defer func() { require.NoError(t, session.Close(context.Background())) }()
	res, err := explore.New(explore.Deps{Browser: session, LLM: g}).Explore(ctx, explore.Input{
		BaseURL: session.BaseURL(), AnalysisKey: f.key, Roles: users})
	require.NoError(t, err)
	return res
}

var larProbed struct {
	once sync.Once
	res  *explore.Result
}

func larProbes(t *testing.T) *explore.Result {
	t.Helper()
	larProbed.once.Do(func() { larProbed.res = larAdmin(t, nil) })
	require.NotNil(t, larProbed.res)
	return larProbed.res
}

// TestEXP03_1_FourSubmissionsFLar (T-EXP-03.1): the customer form of F-LAR gets 4 submissions.
func TestEXP03_1_FourSubmissionsFLar(t *testing.T) {
	res := larProbes(t)
	got := probesOf(res.Report, "/customers/create")
	require.Len(t, got, 4)
	assert.Equal(t, []string{"empty", "invalid", "boundary", "valid"},
		[]string{got[0].Kind, got[1].Kind, got[2].Kind, got[3].Kind})
}

// TestEXP03_2_MessagesFLar (T-EXP-03.2): the messages of required, email and unique are on their
// field of the customer form, with the screenshot of the state.
func TestEXP03_2_MessagesFLar(t *testing.T) {
	m := built(t, larProbes(t))
	email := model.FieldID(model.ScreenID("/customers/create", "GET"), "email")
	for _, kind := range []model.RuleKind{model.RuleRequired, model.RuleEmail, model.RuleUnique} {
		r := ruleOf(t, m, email, kind)
		assert.NotEmpty(t, r.Messages, kind)
		assert.True(t, hasEvidence(m, r, model.EvidenceScreenshot), kind)
	}
}

// TestEXP03_3_DiscrepancyFLar (T-EXP-03.3): the max:255 of the FormRequest against the maxlength
// the app enforces is a discrepancy of the model.
func TestEXP03_3_DiscrepancyFLar(t *testing.T) {
	res := larProbes(t)
	name := model.FieldID(model.ScreenID("/customers/create", "GET"), "name")
	in := res.Model
	in.Claims = append(append([]model.Claim(nil), in.Claims...), model.Claim{Subject: name,
		Predicate: "rule:maxLength", Value: "255", Origin: model.OriginStatic,
		Evidence: []model.Evidence{{Kind: model.EvidenceCode, Ref: "app/Http/Requests/StoreCustomerRequest.php:12",
			Hash: "sha256:" + strings.Repeat("0", 64)}}})
	b, err := model.NewBuilder()
	require.NoError(t, err)
	m, err := b.Build(context.Background(), in)
	require.NoError(t, err)
	assert.NotEmpty(t, m.Discrepancies)
}

// TestEXP07_2_StrongOnceFLar (T-EXP-07.2): the fast model fails once and one strong call is made.
func TestEXP07_2_StrongOnceFLar(t *testing.T) {
	g := &fakeLLM{answer: `{"name": "Rosa Quispe", "email": "rosa.quispe@example.com"}`,
		fail: map[llm.Tier]int{llm.TierFast: 1}}
	res := larAdmin(t, g)
	strong := 0
	for _, c := range res.Report.LLMCalls {
		if c.Tier == llm.TierStrong {
			strong++
		}
	}
	assert.Equal(t, 1, strong)
}

// TestEXP07_3_BudgetFLar (T-EXP-07.3): a budget of 1 call stops the run with pending forms.
func TestEXP07_3_BudgetFLar(t *testing.T) {
	res := larAdmin(t, &fakeLLM{answer: `{}`, budget: 1})
	assert.Equal(t, explore.StopBudget, res.Report.Stopped)
	assert.NotEmpty(t, res.Report.PendingForms)
}
