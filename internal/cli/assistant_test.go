package cli_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/bto"
	"github.com/camtordev/bunji/internal/cli"
	"github.com/camtordev/bunji/internal/config"
	"github.com/camtordev/bunji/internal/llm"
)

func brainFileOf(t *testing.T) string {
	t.Helper()
	data, err := bto.Encode(&bto.Brain{Manifest: bto.Manifest{Name: "shop", Lang: "es"}, Records: []bto.Record{
		{ID: "screen:/clients", Kind: "screen", Status: bto.Code, Src: []bto.Source{{From: "code", Ref: "a:1"}},
			Route: "/clients", Title: "Clientes", Guards: []string{"admin"}}}})
	require.NoError(t, err)
	p := filepath.Join(t.TempDir(), "shop.bto")
	require.NoError(t, os.WriteFile(p, data, 0o600))
	return p
}

// ask answers from a brain; without the key of the model it says so and answers anyway.
func TestAsk(t *testing.T) {
	brain := brainFileOf(t)
	h := newHarness(t)
	require.Equal(t, cli.ExitOK, h.run("ask", "¿quién puede entrar a clientes?", "--brain", brain), h.stderr.String())
	assert.Contains(t, h.stdout.String(), "admin")

	root := projectWithConfig(t, "version: 1\nllm: {provider: anthropic, model: m}\n")
	h = newHarness(t)
	h.deps.Chat = func(config.Config) (llm.Gateway, error) { return nil, llm.ErrMissingAPIKey }
	code := h.run("ask", "clientes", "--brain", brain, "--path", root, "--json")
	require.Equal(t, cli.ExitOK, code, h.stderr.String())
	assert.Contains(t, h.stderr.String(), "ANTHROPIC_API_KEY")
	assert.Contains(t, h.stdout.String(), `"known": true`)

	for _, args := range [][]string{{"ask"}, {"ask", "a", "b"}, {"ask", "a", "--brain", "/none.bto"},
		{"serve", "--brain", brain, "--addr", "nowhere"}} {
		assert.Equal(t, cli.ExitUsage, newHarness(t).run(args...), args)
	}
	assert.NotEqual(t, cli.ExitOK, newHarness(t).run("ask", "a"), "there is no run")
}

// serve listens until it is told to end.
func TestServeEnds(t *testing.T) {
	h := newHarness(t)
	ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
	defer cancel()
	code := cli.New(h.deps).Run(ctx, []string{"serve", "--brain", brainFileOf(t), "--addr", "127.0.0.1:0"})
	assert.Equal(t, cli.ExitOK, code, h.stderr.String())
	assert.Contains(t, h.stdout.String(), "http://127.0.0.1:")
}
