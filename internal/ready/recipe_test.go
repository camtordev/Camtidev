package ready

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/llm"
	"github.com/camtordev/bunji/internal/pipeline"
	"github.com/camtordev/bunji/internal/seed"
)

// built is an application that needs an extension in its image and then a command.
type built struct {
	fakeBox
	recipe, saved string
	// refuses says that the recipe with the change cannot be built.
	refuses bool
}

func (b *built) Text() string { return b.saved }

func (b *built) Amend(ops []json.RawMessage) ([]string, bool, error) {
	if !strings.Contains(string(ops[0]), "gd") {
		return []string{"unknown"}, false, nil
	}
	b.saved = "with gd"
	return nil, true, nil
}

// rebuild is what the pipeline does with the earlier stages.
func (b *built) rebuild() {
	b.ran = append(b.ran, "built")
	if b.refuses {
		b.saved = "plain"
	}
	b.recipe = b.saved
}

func (b *built) Inputs() []pipeline.ArtifactRef { return nil }

func (b *built) Check(context.Context, pipeline.StageEnv, []seed.UserRecord) ([]explore.Login, error) {
	ok := b.recipe == "with gd" && strings.HasPrefix(b.ran[len(b.ran)-1], "app: create")
	return []explore.Login{{Role: "admin", OK: ok, Error: "login rejected"}}, nil
}

// scripted answers in order, the last answer repeating.
type scripted struct {
	answers []string
	last    llm.Call
	calls   int
}

func (m *scripted) Name() string { return "scripted" }

func (m *scripted) Call(_ context.Context, c llm.Call) (llm.Result, error) {
	m.last = c
	m.calls++
	return llm.Result{Text: m.answers[min(m.calls, len(m.answers))-1]}, nil
}

func runUntilReady(t *testing.T, app *built, answers ...string) (*scripted, Outcome) {
	t.Helper()
	m := &scripted{answers: answers}
	gw, err := llm.New(llm.Config{Model: "m"}, llm.Deps{Provider: m})
	require.NoError(t, err)
	env := pipeline.StageEnv{Dir: t.TempDir(), Logger: slog.New(slog.DiscardHandler)}
	app.saved, app.recipe, app.ran = "plain", "plain", []string{"built"}
	s := NewStage(gw, app, nil)
	s.box = func(pipeline.StageEnv) (Containers, Task, error) {
		return app, Task{SrcDir: t.TempDir(), Components: []string{"app"}, Recipe: app,
			Users: []seed.UserRecord{{Role: "admin", Login: "ana"}}}, nil
	}
	err = s.Run(context.Background(), env)
	for builds := 0; err != nil && builds < 3; builds++ {
		require.ErrorIs(t, err, pipeline.ErrRebuild)
		app.rebuild()
		err = s.Run(context.Background(), env)
	}
	require.NoError(t, err)
	var out Outcome
	require.NoError(t, readJSON(env.OutputPath(ReportFile), &out))
	return m, out
}

const (
	create = `{"run":{"component":"app","command":"create","changes":true}}`
	addGD  = `{"why":"needs gd","recipe":[{"op":"add_system_package","component":"app","name":"gd"}]}`
)

// D-25: what the image lacks goes to the recipe, so that it reaches the package. The application is built again, the
// commands run again, and the agent goes on where it was.
func TestEJE03_AgentChangesTheRecipe(t *testing.T) {
	app := &built{}
	m, out := runUntilReady(t, app, create, `{"recipe":[{"op":"x"}]}`, addGD, `{"stop":"never asked"}`)

	assert.True(t, out.Logins[0].OK)
	assert.Equal(t, 1, out.Rebuilds)
	assert.Equal(t, []string{"built", "app: create as ana", "built", "app: create as ana"}, app.ran)
	assert.Len(t, out.Commands, 1)
	assert.Equal(t, 3, m.calls, "with everybody inside there is nothing else to ask")
}

// A change that cannot be built leaves the application as it was, and the agent knows; it cannot ask forever.
func TestEJE03_ChangeThatCannotBeBuilt(t *testing.T) {
	m, out := runUntilReady(t, &built{refuses: true}, addGD, addGD, addGD, `{"stop":"needs gd"}`)

	assert.False(t, out.Logins[0].OK)
	assert.Equal(t, "needs gd", out.Stopped)
	assert.Equal(t, 2, out.Rebuilds)
	var said strings.Builder
	for _, x := range m.last.Messages {
		said.WriteString(x.Content)
	}
	assert.Contains(t, said.String(), "runs without it")
	assert.Contains(t, said.String(), "cannot be built again any more")
}
