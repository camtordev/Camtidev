package sandbox_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/camtidev/internal/execution/executiontest"
	"github.com/camtordev/camtidev/internal/execution/sandbox"
)

// TestEJE08_BuilderStripsOriginsFromCompiledFiles: after the Railpack build, a derived image removes the
// origins from the compiled files, so the SPA calls the API on its own origin (CA-EJE-08.1, 08.3).
func TestEJE08_BuilderStripsOriginsFromCompiledFiles(t *testing.T) {
	cmd := &executiontest.Commander{}
	work := t.TempDir()

	_, err := sandbox.Builder{Commander: cmd}.Build(context.Background(), sandbox.BuildRequest{Dir: "/src",
		Image: "camtidev/x:latest", WorkDir: work, StripOrigins: []string{"http://api.example.com:8080"}})

	require.NoError(t, err)
	require.Len(t, cmd.Calls, 3, "prepare, build, strip")
	strip := strings.Join(cmd.Calls[2].Args, " ")
	assert.Contains(t, strip, "build -t camtidev/x:latest")
	dockerfile, err := os.ReadFile(filepath.Join(work, "strip-origins", "Dockerfile"))
	require.NoError(t, err)
	assert.Contains(t, string(dockerfile), "FROM camtidev/x:latest")
	assert.Contains(t, string(dockerfile), `s|http://api\.example\.com:8080||g`)
}

// TestEJE08_BuilderRejectsUnsafeOrigin: an origin with a quote could break out of the shell command.
func TestEJE08_BuilderRejectsUnsafeOrigin(t *testing.T) {
	req := sandbox.BuildRequest{Dir: "/src", Image: "x", WorkDir: t.TempDir(),
		StripOrigins: []string{"http://a'; rm -rf /"}}

	_, err := sandbox.Builder{Commander: &executiontest.Commander{}}.Build(context.Background(), req)

	assert.ErrorIs(t, err, sandbox.ErrBuild)
}
