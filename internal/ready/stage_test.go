package ready

import (
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/pipeline"
	"github.com/camtordev/bunji/internal/seed"
)

type fakeCheck struct{ ok bool }

func (fakeCheck) Inputs() []pipeline.ArtifactRef { return []pipeline.ArtifactRef{seed.UsersArtifact()} }

func (c fakeCheck) Check(context.Context, pipeline.StageEnv, []seed.UserRecord) ([]explore.Login, error) {
	return []explore.Login{{Role: "admin", Login: "ana", OK: c.ok}}, nil
}

type fakeData struct{ times int }

func (d *fakeData) Again(context.Context, pipeline.StageEnv, []seed.UserRecord) (*seed.Report, error) {
	d.times++
	return &seed.Report{}, nil
}

type fakeBox struct{ ran []string }

func (b *fakeBox) Exec(_ context.Context, component string, env map[string]string, command ...string) (string, error) {
	b.ran = append(b.ran, component+": "+command[len(command)-1]+" as "+env["BUNJI_LOGIN_ADMIN"])
	return "", nil
}

func (b *fakeBox) Restart(_ context.Context, component string) error {
	b.ran = append(b.ran, "restart "+component)
	return nil
}

func (b *fakeBox) Logs(context.Context, string) (string, error) { return "", nil }

// CA-DAT-04.1 (D-25): the stage writes the users that the exploration signs in with, and a resumed run repeats what the
// agent did, in order.
func TestDAT04_1_StageAndItsRevival(t *testing.T) {
	dir := t.TempDir()
	env := pipeline.StageEnv{Dir: dir, Logger: slog.New(slog.DiscardHandler)}
	box, data := &fakeBox{}, &fakeData{}
	users := []seed.UserRecord{{Role: "admin", Login: "ana", Password: "x"}}
	s := NewStage(nil, fakeCheck{ok: true}, data)
	s.box = func(pipeline.StageEnv) (Containers, Task, error) { return box, Task{Users: users}, nil }

	require.NoError(t, s.Run(context.Background(), env))

	var saved []seed.UserRecord
	require.NoError(t, readJSON(filepath.Join(dir, UsersFile), &saved))
	assert.Equal(t, users, saved)
	assert.Len(t, s.Inputs(), 5, "the users are listed once")

	report, err := json.Marshal(Outcome{Commands: []Command{{Component: "db", Command: "fix"}, {Prepare: true},
		{Component: "app", Command: "create"}}})
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(dir, ReportFile), report, 0o600))
	require.NoError(t, s.Revive(context.Background(), env))
	assert.Equal(t, []string{"db: fix as ana", "app: create as ana"}, box.ran)
	assert.Equal(t, 1, data.times)
}

// D-25: without a closed network nothing that a model proposes runs.
func TestDAT04_OpenNetworkRunsNothing(t *testing.T) {
	dir := t.TempDir()
	env := pipeline.StageEnv{Dir: dir, Logger: slog.New(slog.DiscardHandler)}
	s := NewStage(nil, fakeCheck{}, &fakeData{})
	s.box = func(pipeline.StageEnv) (Containers, Task, error) { return nil, Task{}, nil }

	require.NoError(t, s.Run(context.Background(), env))

	require.NoError(t, os.WriteFile(filepath.Join(dir, ReportFile), []byte(`{"commands":[{"command":"x"}]}`), 0o600))
	assert.Error(t, s.Revive(context.Background(), env))
}
