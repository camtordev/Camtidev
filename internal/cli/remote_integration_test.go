//go:build integration

package cli_test

import (
	"net"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/cli"
	"github.com/camtordev/bunji/internal/ingest"
	"github.com/camtordev/bunji/internal/ingest/ingesttest"
)

// remoteHarness runs generate with the real ingest only: these tests stop before any stage.
func remoteHarness(t *testing.T) *harness {
	t.Helper()
	ing, err := ingest.New(ingest.Options{ToolVersion: "test-1"})
	require.NoError(t, err)
	h := newHarness(t)
	h.deps.Generator = cli.NewGenerator(cli.GeneratorDeps{Ingestor: ing, CacheDir: fixedCache(t.TempDir())})
	return h
}

// TestCLI02_4_UnknownReferenceFailsWithItsName covers the command half of T-CLI-02.4 (CA-CLI-02.4): exit code
// 1 and a message that names the reference.
func TestCLI02_4_UnknownReferenceFailsWithItsName(t *testing.T) {
	r := ingesttest.NewRepo(t)
	r.Write("a.txt", "a\n")
	r.Commit("a")
	url := ingesttest.NewGitServer(t, nil).AddRepo(t, "r", r)
	h := remoteHarness(t)

	code := h.run("generate", "--url", url, "--ref", "no-such-branch")

	assert.Equal(t, cli.ExitUsage, code)
	assert.Contains(t, h.stderr.String(), "no-such-branch")
}

// TestCLI02_5_NetworkAndAuthMessagesDiffer covers the command half of T-CLI-02.5 (CA-CLI-02.5).
func TestCLI02_5_NetworkAndAuthMessagesDiffer(t *testing.T) {
	r := ingesttest.NewRepo(t)
	r.Write("a.txt", "a\n")
	r.Commit("a")
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	closed := "http://" + lis.Addr().String() + "/x.git"
	require.NoError(t, lis.Close())
	private := ingesttest.NewGitServer(t, &ingesttest.Auth{User: "dev", Password: "pw"}).AddRepo(t, "p", r)
	h := remoteHarness(t)

	netCode := h.run("generate", "--url", closed, "--ref", "main")
	netMsg := h.stderr.String()
	authCode := h.run("generate", "--url", private, "--ref", "main")
	authMsg := h.stderr.String()

	assert.NotEqual(t, cli.ExitOK, netCode)
	assert.NotEqual(t, cli.ExitOK, authCode)
	assert.NotEqual(t, netMsg, authMsg)
}
