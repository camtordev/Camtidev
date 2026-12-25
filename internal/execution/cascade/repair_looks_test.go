package cascade_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/execution/cascade"
	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
	"github.com/camtordev/bunji/internal/llm"
)

// lookingProvider answers in order and keeps the conversations that it got.
type lookingProvider struct {
	answers []string
	calls   []llm.Call
}

func (p *lookingProvider) Name() string { return "looking" }

func (p *lookingProvider) Call(_ context.Context, c llm.Call) (llm.Result, error) {
	p.calls = append(p.calls, c)
	return llm.Result{Text: p.answers[min(len(p.calls), len(p.answers))-1], Model: c.Model}, nil
}

func repairWith(t *testing.T, answers ...string) (*cascade.LLMRepairer, *lookingProvider, context.Context) {
	t.Helper()
	p := &lookingProvider{answers: answers}
	gw, err := llm.New(llm.Config{Model: "m"}, llm.Deps{Provider: p})
	require.NoError(t, err)
	src := project(t, map[string]string{"package.json": `{"name":"a"}`, "db.js": "connect(process.env.STORE_HOST)\n"})
	return cascade.NewLLMRepairer(gw, nil), p, cascade.WithTarget(context.Background(), input(src).Target)
}

func oneApp() recipe.Recipe {
	return recipe.Recipe{Version: 1, Method: recipe.MethodRailpack, Components: []recipe.Component{{Name: "app",
		Path: ".", Language: "javascript", Image: "bunji/x-app:latest", Port: 3000}},
		Health: recipe.Health{Component: "app", Path: "/", TimeoutSeconds: 60}}
}

// CA-EJE-03.1 (D-25): the model looks at the project before it changes the recipe, knows the variables that the code
// reads and what was already tried.
func TestEJE03_1_RepairLooksAtTheProject(t *testing.T) {
	r, p, ctx := repairWith(t, `{"look":[{"read":"db.js"},{"read":"../../etc/passwd"}]}`,
		`{"operations":[{"op":"set_env","component":"app","name":"STORE_HOST","value":"db"}]}`, `{"operations":[]}`)
	rc := oneApp()
	f := &sandbox.Failure{Stage: sandbox.StageStart, Component: "app", Log: "Error: connect ECONNREFUSED",
		Err: sandbox.ErrBuild}

	next, err := r.Repair(ctx, rc, f)

	require.NoError(t, err)
	assert.Equal(t, "db", next.Components[0].Env["STORE_HOST"])
	require.Len(t, p.calls, 2)
	assert.Contains(t, p.calls[0].Messages[0].Content, "STORE_HOST")
	seen := p.calls[1].Messages[2].Content
	assert.Contains(t, seen, "1: connect(process.env.STORE_HOST)")
	assert.NotContains(t, seen, "root:")

	_, err = r.Repair(ctx, next, f)
	require.NoError(t, err)
	assert.Contains(t, p.calls[2].Messages[0].Content, "BEGIN TRIED 1")
	assert.Contains(t, p.calls[2].Messages[0].Content, "ECONNREFUSED")
}

// The looks have a limit, and a proposal that turns off a check of security is rejected.
func TestEJE03_2_LimitsOfTheRepairAgent(t *testing.T) {
	rc := oneApp()
	f := &sandbox.Failure{Stage: sandbox.StageBuild, Component: "app", Log: "self signed certificate",
		Err: sandbox.ErrBuild}
	r, p, ctx := repairWith(t, `{"look":[{"list":"."}]}`)

	_, err := r.Repair(ctx, rc, f)

	require.NoError(t, err)
	assert.Len(t, p.calls, 6)

	r, _, ctx = repairWith(t, `{"operations":[{"op":"set_build_variable","component":"app",`+
		`"name":"NODE_TLS_REJECT_UNAUTHORIZED","value":"0"}]}`)
	next, err := r.Repair(ctx, rc, f)
	require.NoError(t, err)
	assert.Empty(t, next.Components[0].BuildEnv)
	require.Len(t, r.Entries()[0].Rejected, 1)
	assert.Contains(t, r.Entries()[0].Rejected[0].Reason, "security")
}
