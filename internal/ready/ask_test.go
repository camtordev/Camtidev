package ready

import (
	"context"
	"log/slog"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/execution"
	"github.com/camtordev/bunji/internal/execution/cascade"
	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/pipeline"
	"github.com/camtordev/bunji/internal/seed"
)

// dev answers from a map and records what it was asked.
type dev struct {
	answers map[string]string
	asked   []cascade.Question
}

func (d *dev) Ask(_ context.Context, q cascade.Question) (string, error) {
	d.asked = append(d.asked, q)
	if a, ok := d.answers[q.ID]; ok {
		return a, nil
	}
	return "", &execution.QuestionError{Question: q}
}

// book keeps answers in memory, as the recipe does.
type book map[string]string

func (b book) Saved() map[string]string { return b }

func (b book) Save(id, answer string) error {
	b[id] = answer
	return nil
}

// site lets in the users whose password is the one it knows, once its data is loaded.
type site struct {
	loaded bool
	known  map[string]string
}

func (s *site) Exec(_ context.Context, _ string, _ map[string]string, command ...string) (string, error) {
	s.loaded = s.loaded || command[len(command)-1] == "php artisan db:seed"
	return "", nil
}
func (s *site) Restart(context.Context, string) error        { return nil }
func (s *site) Logs(context.Context, string) (string, error) { return "", nil }

func (s *site) Check(_ context.Context, users []seed.UserRecord) ([]explore.Login, error) {
	var out []explore.Login
	for _, u := range users {
		ok := s.loaded && s.known[u.Login] == u.Password
		l := explore.Login{Role: u.Role, Login: u.Login, OK: ok}
		if !ok {
			l.Error = "rejected"
		}
		out = append(out, l)
	}
	return out, nil
}

func helped(t *testing.T, d Dev, s *site) Outcome {
	t.Helper()
	out := Outcome{Users: []seed.UserRecord{{Role: "admin", Login: "ana@shop.test", Password: "generated"}}}
	logins, err := s.Check(context.Background(), out.Users)
	require.NoError(t, err)
	out.Logins = logins
	require.NoError(t, d.Help(context.Background(), Task{App: "app"}, s, s, &out))
	return out
}

// Encargo 4: the dev says how the data is loaded; it runs, it is kept in the recipe and as a command to repeat, and
// when the users enter nothing else is asked.
func TestDev_LoadsTheData(t *testing.T) {
	asker, kept := &dev{answers: map[string]string{"data.app": "php artisan db:seed"}}, book{}
	s := &site{known: map[string]string{"ana@shop.test": "generated"}}

	out := helped(t, Dev{Asker: asker, Answers: kept}, s)

	assert.True(t, out.Logins[0].OK)
	assert.Equal(t, "php artisan db:seed", kept["data.app"])
	assert.Equal(t, []Command{{Component: "app", Command: "php artisan db:seed",
		Why: "the dev said how the data is loaded"}}, out.Commands)
	require.Len(t, asker.asked, 1)
	assert.Equal(t, cascade.KindData, asker.asked[0].Kind)
}

// Encargo 4: the dev gives the login of a role; its password comes from the environment of bunji and is never kept.
func TestDev_GivesTheUser(t *testing.T) {
	asker := &dev{answers: map[string]string{"data.app": "php artisan db:seed", "users.admin": "boss@shop.test"}}
	kept := book{}
	s := &site{known: map[string]string{"boss@shop.test": "Secret-2026"}}
	getenv := func(name string) string { return map[string]string{"BUNJI_USER_PASSWORD_ADMIN": "Secret-2026"}[name] }

	out := helped(t, Dev{Asker: asker, Answers: kept, Getenv: getenv}, s)

	assert.True(t, out.Logins[0].OK)
	assert.Equal(t, "boss@shop.test", out.Users[0].Login)
	assert.Equal(t, map[string]string{"data.app": "php artisan db:seed", "users.admin": "boss@shop.test"},
		map[string]string(kept))
	assert.NotContains(t, kept, "password.admin")
}

// Encargo 4: without the variable the password is asked, with the name of the variable, and not kept.
func TestDev_AsksThePassword(t *testing.T) {
	asker := &dev{answers: map[string]string{"data.app": "none", "users.admin": "boss@shop.test",
		"password.admin": "Secret-2026"}}
	kept := book{}
	s := &site{loaded: true, known: map[string]string{"boss@shop.test": "Secret-2026"}}

	out := helped(t, Dev{Asker: asker, Answers: kept}, s)

	assert.True(t, out.Logins[0].OK)
	require.Len(t, asker.asked, 3)
	assert.Equal(t, cascade.KindPassword, asker.asked[2].Kind)
	assert.Equal(t, "BUNJI_USER_PASSWORD_ADMIN", asker.asked[2].Error)
	assert.Equal(t, "none", kept["data.app"], "a declined question is not asked again")
	for _, v := range kept {
		assert.NotEqual(t, "Secret-2026", v)
	}
}

// Encargo 4: with nobody in front the answers kept before are used, and nothing is asked; without them nothing
// changes, as before.
func TestDev_WithoutAnybody(t *testing.T) {
	s := &site{known: map[string]string{"boss@shop.test": "Secret-2026"}}
	getenv := func(string) string { return "Secret-2026" }
	kept := book{"data.app": "php artisan db:seed", "users.admin": "boss@shop.test"}

	out := helped(t, Dev{Answers: kept, Getenv: getenv}, s)
	assert.True(t, out.Logins[0].OK)

	out = helped(t, Dev{}, &site{})
	assert.False(t, out.Logins[0].OK)
	assert.Empty(t, out.Commands)
}

// Encargo 4: the recipe keeps the answers of the dev and refuses a password.
func TestDev_RecipeKeepsAnswersButNoPassword(t *testing.T) {
	path := filepath.Join(t.TempDir(), recipe.FileName)
	require.NoError(t, recipe.Save(path, recipe.Recipe{Version: 1}))
	r := savedRecipe(path)

	require.NoError(t, r.Save("users.admin", "boss@shop.test"))
	require.Error(t, r.Save("password.admin", "Secret-2026"))

	assert.Equal(t, map[string]string{"users.admin": "boss@shop.test"}, r.Saved())
}

// Encargo 4: the stage asks the dev after the agent, when the users still do not enter.
func TestDev_TheStageAsks(t *testing.T) {
	asker := &dev{}
	s := NewStage(nil, fakeCheck{}, &fakeData{}).WithAsker(asker)
	s.box = func(pipeline.StageEnv) (Containers, Task, error) {
		return &fakeBox{}, Task{App: "app", Users: []seed.UserRecord{{Role: "admin", Login: "ana"}}}, nil
	}

	require.NoError(t, s.Run(context.Background(), pipeline.StageEnv{Dir: t.TempDir(),
		Logger: slog.New(slog.DiscardHandler)}))

	require.NotEmpty(t, asker.asked)
	assert.Equal(t, "data.app", asker.asked[0].ID)
}
