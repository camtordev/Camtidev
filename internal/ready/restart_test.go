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

	"github.com/camtordev/bunji/internal/pipeline"
	"github.com/camtordev/bunji/internal/seed"
)

// D-25: a resumed run restarts what the agent restarted, in its place among the commands.
func TestDAT04_1_RevivalRestartsInOrder(t *testing.T) {
	dir, box := t.TempDir(), &fakeBox{}
	env := pipeline.StageEnv{Dir: dir, Logger: slog.New(slog.DiscardHandler)}
	s := NewStage(nil, fakeCheck{ok: true}, &fakeData{})
	s.box = func(pipeline.StageEnv) (Containers, Task, error) { return box, Task{}, nil }
	report, err := json.Marshal(Outcome{Commands: []Command{{Component: "app", Command: "generate"},
		{Component: "app", Restart: true}, {Component: "app", Command: "create"}}})
	require.NoError(t, err)
	users, err := json.Marshal([]seed.UserRecord{{Role: "admin", Login: "ana"}})
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(dir, ReportFile), report, 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, UsersFile), users, 0o600))

	require.NoError(t, s.Revive(context.Background(), env))

	assert.Equal(t, []string{"app: generate as ana", "restart app", "app: create as ana"}, box.ran)
}
