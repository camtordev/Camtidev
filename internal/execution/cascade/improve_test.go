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
		"server.js": "const m = new Mailer(process.env.MAILER_KEY);\nif (!process.env.MAILER_KEY) { warn() }\n"}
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
	assert.Equal(t, "/", res.Recipe.Health.Path)

	other := &broken{key: "NOBODY_KNOWS"}
	res = run(other)
	assert.Len(t, other.started, 3, "the recipe is the first one again")
	assert.Empty(t, res.Recipe.Components[0].Env["MAILER_KEY"])
	assert.Equal(t, sandbox.UnknownPath, res.Recipe.Health.Path)
}
