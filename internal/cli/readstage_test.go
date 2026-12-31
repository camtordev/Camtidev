package cli_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/bto"
	"github.com/camtordev/bunji/internal/cli"
	"github.com/camtordev/bunji/internal/cli/clitest"
	"github.com/camtordev/bunji/internal/config"
	"github.com/camtordev/bunji/internal/execution"
	"github.com/camtordev/bunji/internal/ingest"
)

// neverStarts is a sandbox where no system starts.
type neverStarts struct{ execution.Runner }

func (neverStarts) Prepare(context.Context, execution.Project) (*execution.Plan, error) {
	return nil, execution.ErrNotStarted
}

func (neverStarts) Stop(context.Context, *execution.System) error { return nil }

const flaskApp = `from flask import Flask, render_template, request
app = Flask(__name__)

@app.route('/clients')
def clients():
    return render_template('clients.html')

@app.route('/secret')
def secret():
    return render_template('secret.html')
`

func flaskRepo(t *testing.T) string {
	t.Helper()
	dir := gitRepo(t)
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "templates"), 0o750))
	for name, text := range map[string]string{
		"app.py": flaskApp, "requirements.txt": "flask\n",
		"templates/clients.html": `<h1>Clients</h1><a href="/secret">Vault</a><form method="post">` +
			`<input name="email" type="email" required></form>`,
		"templates/secret.html": `<h1>Vault</h1>`,
	} {
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600))
	}
	for _, args := range [][]string{{"add", "-A"},
		{"-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-qm", "app"}} {
		out, err := exec.CommandContext(t.Context(), "git", append([]string{"-C", dir}, args...)...).CombinedOutput()
		require.NoError(t, err, string(out))
	}
	return dir
}

// TestReadStage_AFailedRunKeepsTheBrainOfTheCode: the system does not start, and the dev has the brain of its code
// anyway (ADR-034), without the paths that config.yml excludes.
func TestReadStage_AFailedRunKeepsTheBrainOfTheCode(t *testing.T) {
	cache := t.TempDir()
	ing, err := ingest.New(ingest.Options{ToolVersion: "test"})
	require.NoError(t, err)
	gen := cli.NewGenerator(cli.GeneratorDeps{Ingestor: ing, Runner: neverStarts{},
		CacheDir: func() (string, error) { return cache, nil }})
	cfg := config.Default()
	cfg.ExcludePaths = []string{"/secret"}

	res, err := gen.Generate(t.Context(), cli.GenerateRequest{Path: flaskRepo(t), Config: cfg, HTML: true})
	require.ErrorIs(t, err, execution.ErrNotStarted)
	require.FileExists(t, res.CodeBrain)
	require.FileExists(t, res.CodeBrainHTML)
	assert.Empty(t, res.Brain)

	data, err := os.ReadFile(res.CodeBrain)
	require.NoError(t, err)
	b, err := bto.Decode(data)
	require.NoError(t, err)
	assert.Contains(t, b.ByID(), "screen:/clients")
	assert.Contains(t, b.ByID(), "field:/clients#email")
	for _, r := range b.Records {
		assert.NotContains(t, r.ID+r.GoesTo+r.Route, "secret")
	}
	page, err := os.ReadFile(res.CodeBrainHTML)
	require.NoError(t, err)
	assert.NotContains(t, string(page), "/secret")
}

// TestReadOnly_ReadsWithoutPreparingAnything: without a key nothing is wired, built or started (D-26).
func TestReadOnly_ReadsWithoutPreparingAnything(t *testing.T) {
	cache := t.TempDir()
	ing, err := ingest.New(ingest.Options{ToolVersion: "test"})
	require.NoError(t, err)
	gen := cli.NewGenerator(cli.GeneratorDeps{Ingestor: ing, Runner: neverStarts{},
		CacheDir: func() (string, error) { return cache, nil },
		Wire: func(context.Context, cli.WireRequest) (cli.Wiring, error) {
			t.Error("the run prepared the sandbox")
			return cli.Wiring{}, nil
		}})
	res, err := gen.Generate(t.Context(), cli.GenerateRequest{Path: flaskRepo(t), Config: config.Default(),
		ReadOnly: true})
	require.NoError(t, err)
	assert.FileExists(t, res.CodeBrain)
	assert.Empty(t, res.CodeBrainHTML)
	assert.Len(t, res.Status.Stages, 2)
}

// TestGenerateSaysWhereTheBrainOfTheCodeIs: the message of a failed run names it.
func TestGenerateSaysWhereTheBrainOfTheCodeIs(t *testing.T) {
	h := newHarness(t)
	h.deps.Generator = &clitest.GeneratorStub{Err: execution.ErrNotStarted,
		Result: cli.GenerateResult{Workspace: "/ws", CodeBrain: "/ws/read/code.bto"}}
	h.run("generate", "--path", t.TempDir())
	assert.Contains(t, h.stderr.String(), "/ws/read/code.bto")
	h.deps.Generator = &clitest.GeneratorStub{Result: cli.GenerateResult{Workspace: "/ws",
		CodeBrain: "/ws/read/code.bto", CodeBrainHTML: "/ws/read/code.bto.html"}}
	h.run("generate", "--path", t.TempDir(), "--html")
	assert.Contains(t, h.stdout.String(), "/ws/read/code.bto\n")
	assert.Contains(t, h.stdout.String(), "/ws/read/code.bto.html\n")
	h = newHarness(t)
	h.deps.Generator = &clitest.GeneratorStub{Err: execution.ErrNotStarted,
		Result: cli.GenerateResult{Workspace: "/ws", CodeBrain: "/ws/read/code.bto"}}
	h.run("generate", "--path", t.TempDir(), "--json")
	assert.Contains(t, h.stdout.String(), `"code_brain": "/ws/read/code.bto"`)
	validateAgainstSchema(t, "generate.schema.json", h.stdout.Bytes())
}

// TestReplicaIsAnOption: generate makes the replica only when it is asked for (D-28).
func TestReplicaIsAnOption(t *testing.T) {
	for args, want := range map[string]bool{"": false, "--replica": true, "--replica --app=http://localhost:1": false} {
		h := newHarness(t)
		stub := &clitest.GeneratorStub{Result: generated(true)}
		h.deps.Generator = stub
		h.run(append([]string{"generate", "--path", t.TempDir()}, strings.Fields(args)...)...)
		require.Len(t, stub.Requests, 1, args)
		assert.Equal(t, want, stub.Requests[0].Replica, args)
	}
}
