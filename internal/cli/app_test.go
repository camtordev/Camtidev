package cli_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/bto"
	"github.com/camtordev/bunji/internal/cli"
	"github.com/camtordev/bunji/internal/cli/clitest"
	"github.com/camtordev/bunji/internal/config"
	"github.com/camtordev/bunji/internal/ingest"
	"github.com/camtordev/bunji/internal/live"
	"github.com/camtordev/bunji/internal/llm"
)

// TestAppOfTheDev: with --app the run visits the system that is already running. It prepares no sandbox, joins what
// it sees with the code, and follows no link that the code does not prove harmless (ADR-035).
func TestAppOfTheDev(t *testing.T) {
	var deleted atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/clients/hapus") {
			deleted.Add(1)
		}
		_, _ = fmt.Fprint(w, `<title>Clients</title><h1>Clients</h1><a href="/clients">All</a> `+
			`<a href="/clients/hapus/1">Hapus</a><form method="post"><input name="email" type="email" required></form>`)
	}))
	defer srv.Close()
	cache := t.TempDir()
	ing, err := ingest.New(ingest.Options{ToolVersion: "test"})
	require.NoError(t, err)
	gen := cli.NewGenerator(cli.GeneratorDeps{Ingestor: ing, Runner: neverStarts{},
		CacheDir: func() (string, error) { return cache, nil },
		Wire: func(_ context.Context, req cli.WireRequest) (cli.Wiring, error) {
			assert.True(t, req.OnlyLLM, "the run prepared the sandbox")
			return cli.Wiring{}, nil
		}})

	res, err := gen.Generate(t.Context(), cli.GenerateRequest{Path: flaskRepo(t), Config: config.Default(),
		App: &cli.RunningApp{URL: srv.URL}})
	if err != nil && strings.Contains(err.Error(), live.ErrNoBrowser.Error()) {
		t.Skip(err)
	}
	require.NoError(t, err)

	data, err := os.ReadFile(res.Brain)
	require.NoError(t, err)
	b, err := bto.Decode(data)
	require.NoError(t, err)
	assert.Equal(t, bto.Both, b.ByID()["screen:/clients"].Status)
	assert.Equal(t, bto.Both, b.ByID()["field:/clients#email"].Status)
	assert.Zero(t, deleted.Load(), "a link of the page deleted a record")
	assert.Contains(t, strings.Join(b.Manifest.Missing, " "), "/clients/hapus")
}

// TestAppFlags: with --llm none, --app needs no model, and its users are the ones of config.yml
// or of the file of --users.
func TestAppFlags(t *testing.T) {
	root := projectWithConfig(t, "version: 1\nllm: {provider: openai, model: m}\nroles:\n"+
		"  - name: admin\n    users:\n      - {login: a@b.c, password: pw}\n")
	run := func(args ...string) (*harness, *clitest.GeneratorStub, cli.ExitCode) {
		h := newHarness(t)
		stub := &clitest.GeneratorStub{Result: generated(true)}
		h.deps.Generator = stub
		h.deps.CheckLLM = func(context.Context, config.Config) error {
			t.Error("the model was checked")
			return llm.ErrUnauthorized
		}
		return h, stub, h.run(append([]string{"generate", "--path", root, "--llm", "none"}, args...)...)
	}
	_, stub, code := run("--app", "http://localhost:3000", "--login", "/entrar")
	require.Equal(t, cli.ExitOK, code)
	assert.Equal(t, &cli.RunningApp{URL: "http://localhost:3000", Login: "/entrar",
		Users: []live.User{{Role: "admin", User: "a@b.c", Password: "pw"}}}, stub.Requests[0].App)

	file := filepath.Join(t.TempDir(), "users.json")
	require.NoError(t, os.WriteFile(file, []byte(`[{"role":"staff","user":"s","password":"x"}]`), 0o600))
	_, stub, code = run("--app", "http://localhost:3000", "--users", file)
	require.Equal(t, cli.ExitOK, code)
	assert.Equal(t, []live.User{{Role: "staff", User: "s", Password: "x"}}, stub.Requests[0].App.Users)

	h, stub, code := run("--app", "localhost:3000")
	assert.Equal(t, cli.ExitUsage, code)
	assert.Contains(t, h.stderr.String(), "localhost:3000")
	assert.Empty(t, stub.Requests)

	require.NoError(t, os.WriteFile(file, []byte(`{"password":"topsecret"`), 0o600))
	h, _, code = run("--app", "http://localhost:3000", "--users", file)
	assert.Equal(t, cli.ExitUsage, code)
	assert.NotContains(t, h.stderr.String(), "topsecret")
}
