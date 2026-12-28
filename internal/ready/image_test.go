package ready

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/pipeline"
	"github.com/camtordev/bunji/internal/seed"
)

// audited is a Laravel application whose command of data stops because the image lacks gd and intl (internara).
type audited struct {
	fakeBox
	text    string
	amended [][]json.RawMessage
	builds  int
}

func (a *audited) Text() string { return a.text }

func (a *audited) Amend(ops []json.RawMessage) ([]string, bool, error) {
	a.amended = append(a.amended, ops)
	return nil, true, nil
}

func (a *audited) Inputs() []pipeline.ArtifactRef { return nil }

func (a *audited) Check(context.Context, pipeline.StageEnv, []seed.UserRecord) ([]explore.Login, error) {
	return []explore.Login{{Role: "admin", OK: a.builds > 0, Error: "login rejected"}}, nil
}

// The cause is above the last line of the output, which is the one that the report keeps as the error.
const preflight = "  Requirements\n  Extension: xml .............. xml loaded\n" +
	"  Extension: gd ................ gd missing\n  Extension: intl ............ intl missing\n" +
	"  CLI Animations (pcntl) ....... Missing (animations disabled)\n" +
	"Pre-flight audit failed. Please fix the issues above"

// HU-DAT-04 (E-117): without a model, what the command of data says that the image lacks goes to the recipe in one
// change, the application is built once more, and the users enter.
func TestDAT04_ImageFromWhatTheDataSaid(t *testing.T) {
	data, err := recipe.Encode(recipe.Recipe{Version: 1, Method: recipe.MethodRailpack,
		Components: []recipe.Component{{Name: "app", Path: ".", Language: "php", Port: 8080}}})
	require.NoError(t, err)
	app := &audited{text: string(data)}
	env := pipeline.StageEnv{Dir: t.TempDir(), Logger: slog.New(slog.DiscardHandler)}
	s := NewStage(nil, app, nil)
	s.box = func(pipeline.StageEnv) (Containers, Task, error) {
		return app, Task{SrcDir: t.TempDir(), App: "app", Components: []string{"app"}, Image: app,
			DataLogs: []string{preflight}, Users: []seed.UserRecord{{Role: "admin", Login: "ana"}}}, nil
	}

	err = s.Run(context.Background(), env)
	require.ErrorIs(t, err, pipeline.ErrRebuild)
	app.builds++
	require.NoError(t, s.Run(context.Background(), env))

	require.Len(t, app.amended, 1, "one change and one build")
	assert.Contains(t, string(app.amended[0][0]), `"value":"gd,intl"`)
	var out Outcome
	require.NoError(t, readJSON(env.OutputPath(ReportFile), &out))
	assert.True(t, out.Logins[0].OK)
	assert.Equal(t, 1, out.Rebuilds)
}

// HU-DAT-04 (E-117): a log that names nothing of the image changes nothing.
func TestDAT04_NothingForTheImage(t *testing.T) {
	app := &audited{text: "version: 1"}
	env := pipeline.StageEnv{Dir: t.TempDir(), Logger: slog.New(slog.DiscardHandler)}
	s := NewStage(nil, app, nil)
	s.box = func(pipeline.StageEnv) (Containers, Task, error) {
		return app, Task{SrcDir: t.TempDir(), App: "app", Image: app, DataLogs: []string{"SQLSTATE[23000]"},
			Users: []seed.UserRecord{{Role: "admin", Login: "ana"}}}, nil
	}
	require.NoError(t, s.Run(context.Background(), env))
	assert.Empty(t, app.amended)
	assert.False(t, strings.Contains(app.text, "gd"))
}
