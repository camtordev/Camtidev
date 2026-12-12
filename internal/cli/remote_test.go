package cli_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/camtordev/bunji/internal/cli"
)

// TestCLI02_URLFlagsAreValidated covers the usage rules of --url (HU-CLI-02): it needs --ref and excludes
// --path, both with exit code 1 and before anything runs.
func TestCLI02_URLFlagsAreValidated(t *testing.T) {
	h := newHarness(t)
	h.deps.Generator = failingGenerator{t}

	assert.Equal(t, cli.ExitUsage, h.run("generate", "--url", "https://example.invalid/r.git"))
	assert.Contains(t, h.stderr.String(), "--ref")

	assert.Equal(t, cli.ExitUsage, h.run("generate", "--url", "https://example.invalid/r.git", "--ref", "main",
		"--path", "."))
	assert.Contains(t, h.stderr.String(), "--path")
}

type failingGenerator struct{ t *testing.T }

func (f failingGenerator) Generate(context.Context, cli.GenerateRequest) (cli.GenerateResult, error) {
	f.t.Fatal("the generator must not run with invalid flags")
	return cli.GenerateResult{}, nil
}
