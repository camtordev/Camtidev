//go:build integration

package execution_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/execution/executiontest"
	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

// TestEJE01_1_ComposeUnchanged: F-CMP starts with its own compose file, which is not modified.
func TestEJE01_1_ComposeUnchanged(t *testing.T) {
	src := executiontest.Fixture(t, "f-cmp")
	compose := filepath.Join(src, "docker-compose.yml")
	before := fileHash(t, compose)
	eng := newEngine(t)
	p := project(t, src, "eje0101cmp")
	plan, sys := run(t, eng, p)
	assert.Equal(t, recipe.MethodCompose, plan.Recipe.Method)
	status, body := get(t, sys.URL+"/")
	assert.Equal(t, 200, status)
	assert.Contains(t, body, "F-CMP funciona")
	assert.Equal(t, before, fileHash(t, compose), "the original compose file is untouched")
	require.NoError(t, eng.Stop(ctx(t), sys))
}

// TestEJE01_2_WebServiceAndPort: with two services, the recipe names the web service and its port.
func TestEJE01_2_WebServiceAndPort(t *testing.T) {
	src := executiontest.Fixture(t, "f-cmp")
	eng := newEngine(t)
	p := project(t, src, "eje0102cmp")
	_, sys := run(t, eng, p)
	saved, err := recipe.Load(filepath.Join(p.WorkDir, recipe.FileName))
	require.NoError(t, err)
	require.NotNil(t, saved.Compose)
	assert.Equal(t, recipe.Compose{File: "docker-compose.yml", WebService: "web", Port: 80,
		Database: &recipe.ComposeDatabase{Service: "db", Engine: sandbox.EnginePostgres}}, *saved.Compose)
	assert.Equal(t, "web", sys.Web)
	require.NoError(t, eng.Stop(ctx(t), sys))
}

// TestEJE01_3_ComposeFailureTriesRailpack: with a missing image the compose step fails, the error is
// recorded and Railpack is tried.
func TestEJE01_3_ComposeFailureTriesRailpack(t *testing.T) {
	src := executiontest.Fixture(t, "f-cmp")
	compose := filepath.Join(src, "docker-compose.yml")
	data, err := os.ReadFile(compose)
	require.NoError(t, err)
	broken := strings.Replace(string(data), "image: nginx:1.27-alpine", "image: bunji-test/does-not-exist:0", 1)
	require.NoError(t, os.WriteFile(compose, []byte(broken), 0o600))
	eng := newEngine(t)
	p := project(t, src, "eje0103cmp")
	plan, prepErr := eng.Prepare(ctx(t), p)
	rep := readReport(t, p)
	require.GreaterOrEqual(t, len(rep.Attempts), 2)
	assert.Equal(t, "compose", rep.Attempts[0].Method)
	assert.False(t, rep.Attempts[0].OK)
	assert.Contains(t, rep.Attempts[0].Error, "does-not-exist")
	assert.Equal(t, "railpack", rep.Attempts[1].Method, "Railpack is tried after compose")
	if prepErr == nil {
		sys, err := eng.Start(ctx(t), plan)
		require.NoError(t, err)
		require.NoError(t, eng.Stop(ctx(t), sys))
	}
}
