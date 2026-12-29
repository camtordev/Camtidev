package cascade

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

// broken is a launcher of an application that starts, but whose pages fail unless it has a key.
type broken struct {
	key     string
	started []map[string]string
}

func (b *broken) Build(context.Context, sandbox.Target, recipe.Recipe) error { return nil }
func (b *broken) Down(context.Context, sandbox.Target, recipe.Recipe) error  { return nil }

func (b *broken) Up(_ context.Context, _ sandbox.Target, rc recipe.Recipe) (*sandbox.Running, error) {
	env := rc.Clone().Components[0].Env
	b.started = append(b.started, env)
	if env[b.key] != "" {
		return &sandbox.Running{}, nil
	}
	return &sandbox.Running{HealthPath: sandbox.UnknownPath,
		Log: "Error: Missing API key. Pass it to the constructor"}, nil
}

// CA-EJE-06.2: an application that is up but answers every page with an error is not left so: it gets what its code
// reads without a value, also when another place asks whether it is there, and keeps it only if its pages answer.
func TestEJE06_2_ApplicationThatStartsBroken(t *testing.T) {
	files := map[string]string{"package.json": `{"name":"x","scripts":{"start":"node server.js"}}`,
		"server.js": "const m = new Mailer(process.env.MAILER_KEY, process.env.BETTER_AUTH_URL);\n" +
			"if (!process.env.MAILER_KEY) { warn() }\n"}
	run := func(b *broken) *Result {
		res, err := Cascade{Launcher: b}.Run(context.Background(), Input{
			Target: sandbox.Target{Project: "p", SrcDir: write(t, t.TempDir(), files)}})
		require.NoError(t, err)
		return res
	}

	good := &broken{key: "MAILER_KEY"}
	res := run(good)
	assert.Len(t, good.started, 2)
	assert.NotEmpty(t, res.Recipe.Components[0].Env["MAILER_KEY"])
	assert.NotContains(t, res.Recipe.Components[0].Env, "BETTER_AUTH_URL")
	assert.Equal(t, "/", res.Recipe.Health.Path)

	other := &broken{key: "NOBODY_KNOWS"}
	res = run(other)
	assert.Len(t, other.started, 3, "the recipe is the first one again")
	assert.Empty(t, res.Recipe.Components[0].Env["MAILER_KEY"])
	assert.Equal(t, sandbox.UnknownPath, res.Recipe.Health.Path)
}

// asking is a launcher of an application that answers and says in its log that a variable is missing.
type asking struct {
	broken
	stops bool // with the variable it does not start
}

func (a *asking) Up(_ context.Context, _ sandbox.Target, rc recipe.Recipe) (*sandbox.Running, error) {
	env := rc.Clone().Components[0].Env
	a.started = append(a.started, env)
	if env["AUTH_KEY"] == "" {
		return &sandbox.Running{Log: "[Error: You are using the default secret. Please set `AUTH_KEY` in your " +
			"environment variables]\nMAIL_KEY is not set, no mail is sent\n"}, nil
	}
	if a.stops {
		return nil, &sandbox.Failure{Stage: sandbox.StageStart, Component: "app", Log: "x", Err: sandbox.ErrBuild}
	}
	return &sandbox.Running{}, nil
}

// CA-EJE-06.2: an application that answers but says in its errors which variable it lacks gets it; a notice of
// something that it does without is no error, and a value with which it no longer starts is taken back.
func TestEJE06_2_ApplicationThatAsksForAVariable(t *testing.T) {
	for _, stops := range []bool{false, true} {
		a := &asking{stops: stops}
		res, err := Cascade{Launcher: a}.Run(context.Background(), Input{Target: sandbox.Target{Project: "p",
			SrcDir: write(t, t.TempDir(), map[string]string{"package.json": `{"scripts":{"start":"node a.js"}}`})}})
		require.NoError(t, err)
		env := res.Recipe.Components[0].Env
		assert.Equal(t, !stops, env["AUTH_KEY"] != "")
		assert.NotContains(t, env, "MAIL_KEY")
		assert.Len(t, a.started, map[bool]int{false: 2, true: 3}[stops])
	}
}
