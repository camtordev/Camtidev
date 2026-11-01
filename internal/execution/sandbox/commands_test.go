package sandbox_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/camtidev/internal/execution/executiontest"
	"github.com/camtordev/camtidev/internal/execution/sandbox"
)

type patcher struct{ paths []string }

func (p *patcher) PatchPlan(_ context.Context, path string) error {
	p.paths = append(p.paths, path)
	return nil
}

func TestBuilderPreparesAndBuildsWithSecrets(t *testing.T) {
	cmd := &executiontest.Commander{}
	p := &patcher{}
	work := t.TempDir()
	b := sandbox.Builder{Commander: cmd, Patcher: p}
	_, err := b.Build(context.Background(), sandbox.BuildRequest{Dir: "/src", Image: "camtidev/x:latest",
		Env: map[string]string{"RAILPACK_SPA_OUTPUT_DIR": "build"}, WorkDir: work})
	require.NoError(t, err)
	require.Len(t, cmd.Calls, 2)
	plan := filepath.Join(work, "railpack-plan.json")
	assert.Equal(t, []string{"prepare", "/src", "--plan-out", plan, "--env", "RAILPACK_SPA_OUTPUT_DIR=build"},
		cmd.Calls[0].Args)
	build := strings.Join(cmd.Calls[1].Args, " ")
	assert.Contains(t, build, "buildx build --load -t camtidev/x:latest")
	assert.Contains(t, build, "BUILDKIT_SYNTAX=ghcr.io/railwayapp/railpack-frontend:v0.43.0")
	assert.Contains(t, build, "--secret id=RAILPACK_SPA_OUTPUT_DIR,env=RAILPACK_SPA_OUTPUT_DIR")
	assert.Equal(t, []string{"RAILPACK_SPA_OUTPUT_DIR=build"}, cmd.Calls[1].Env)
	assert.Equal(t, []string{plan}, p.paths)
	assert.FileExists(t, filepath.Join(work, "build.log"))
}

func TestBuilderPrepareFailure(t *testing.T) {
	cmd := &executiontest.Commander{Respond: func(sandbox.Cmd) (string, error) {
		return "No start command could be found", errors.New("exit status 1")
	}}
	log, err := sandbox.Builder{Commander: cmd}.Build(context.Background(),
		sandbox.BuildRequest{Dir: "/src", Image: "x", WorkDir: t.TempDir()})
	require.ErrorIs(t, err, sandbox.ErrPrepare)
	assert.Contains(t, log, "No start command")
	assert.Len(t, cmd.Calls, 1)
}

func TestCheckVersion(t *testing.T) {
	cmd := &executiontest.Commander{Respond: func(sandbox.Cmd) (string, error) { return "railpack version 0.9.0", nil }}
	require.ErrorIs(t, sandbox.Builder{Commander: cmd}.CheckVersion(context.Background()), sandbox.ErrRailpackVersion)
	cmd.Respond = func(sandbox.Cmd) (string, error) { return "railpack version 0.43.0", nil }
	require.NoError(t, sandbox.Builder{Commander: cmd}.CheckVersion(context.Background()))
}

func TestComposeExecKeepsValuesOutOfArgs(t *testing.T) {
	cmd := &executiontest.Commander{}
	c := sandbox.NewCompose(cmd, "camtidev-x", "/src", "/src/docker-compose.yml", "/ws/override.yml")
	_, err := c.Exec(context.Background(), "app", map[string]string{"CAMTIDEV_PASSWORD": "s3cret"}, "php", "-v")
	require.NoError(t, err)
	args := strings.Join(cmd.Calls[0].Args, " ")
	assert.Equal(t, "compose -p camtidev-x --project-directory /src -f /src/docker-compose.yml -f /ws/override.yml "+
		"exec -T -e CAMTIDEV_PASSWORD app php -v", args)
	assert.NotContains(t, args, "s3cret")
	assert.Equal(t, []string{"CAMTIDEV_PASSWORD=s3cret"}, cmd.Calls[0].Env)
}

func TestUpFailureSavesLogsOfEveryContainer(t *testing.T) {
	cmd := &executiontest.Commander{Respond: func(c sandbox.Cmd) (string, error) {
		args := strings.Join(c.Args, " ")
		switch {
		case strings.Contains(args, " up "):
			return "container app exited (1)", errors.New("exit status 1")
		case strings.Contains(args, "config --services"):
			return "app\ndb\n", nil
		case strings.Contains(args, "logs"):
			return "log of " + c.Args[len(c.Args)-1], nil
		}
		return "", nil
	}}
	work := t.TempDir()
	src := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(src, ".env.example"), []byte("APP_KEY=\n"), 0o600))
	sb := sandbox.New(sandbox.Options{Commander: cmd})
	_, err := sb.Up(context.Background(), sandbox.Target{Project: "p", RunID: "p", SrcDir: src, WorkDir: work},
		railpackRecipe())
	var f *sandbox.Failure
	require.ErrorAs(t, err, &f)
	assert.Equal(t, sandbox.StageStart, f.Stage)
	assert.Equal(t, "app", f.Component)
	assert.Contains(t, f.Log, "log of db")
	for _, svc := range []string{"app", "db"} {
		data, err := os.ReadFile(filepath.Join(work, "logs", svc+".log"))
		require.NoError(t, err)
		assert.Equal(t, "log of "+svc, string(data))
	}
}
