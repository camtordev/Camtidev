//go:build integration

package execution_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/camtordev/camtidev/internal/execution"
	"github.com/camtordev/camtidev/internal/execution/cascade"
	"github.com/camtordev/camtidev/internal/execution/executiontest"
)

// newEngine returns the Docker engine; the session build workaround applies only when its
// variables are set (never in CI).
func newEngine(t *testing.T) *execution.Engine {
	t.Helper()
	logger := slog.New(slog.NewTextHandler(testWriter{t}, &slog.HandlerOptions{Level: slog.LevelInfo}))
	return execution.New(execution.Deps{Patcher: executiontest.SessionPatcher(), Logger: logger})
}

type testWriter struct{ t *testing.T }

func (w testWriter) Write(p []byte) (int, error) {
	w.t.Log(strings.TrimRight(string(p), "\n"))
	return len(p), nil
}

// project returns a Project over src with a unique key, and removes its containers and images at
// the end of the test.
func project(t *testing.T, src, key string) execution.Project {
	t.Helper()
	p := execution.Project{Key: key, SrcDir: src, WorkDir: filepath.Join(t.TempDir(), "execution")}
	executiontest.RemoveImages(t, execution.ProjectName(key))
	executiontest.RemoveProject(t, execution.ProjectName(key))
	return p
}

// ctx returns a context bounded for a build and start.
func ctx(t *testing.T) context.Context {
	t.Helper()
	c, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
	t.Cleanup(cancel)
	return c
}

// run prepares and starts p.
func run(t *testing.T, eng *execution.Engine, p execution.Project) (*execution.Plan, *execution.System) {
	t.Helper()
	plan, err := eng.Prepare(ctx(t), p)
	require.NoError(t, err)
	sys, err := eng.Start(ctx(t), plan)
	require.NoError(t, err)
	return plan, sys
}

func get(t *testing.T, url string) (int, string) {
	t.Helper()
	req, err := http.NewRequestWithContext(ctx(t), http.MethodGet, url, nil)
	require.NoError(t, err)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	return resp.StatusCode, string(body)
}

func readReport(t *testing.T, p execution.Project) cascade.Result {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(p.WorkDir, execution.ReportFile))
	require.NoError(t, err)
	var res cascade.Result
	require.NoError(t, json.Unmarshal(data, &res))
	return res
}

func fileHash(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func setEnvExample(t *testing.T, src string, edit func(string) string) {
	t.Helper()
	path := filepath.Join(src, ".env.example")
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(path, []byte(edit(string(data))), 0o600))
}

func errorsIsTarget(err error) bool {
	return errors.Is(err, execution.ErrNotStarted) || errors.Is(err, execution.ErrNeedsAnswer)
}
