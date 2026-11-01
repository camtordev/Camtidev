package cli_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/camtidev/internal/cli"
	"github.com/camtordev/camtidev/internal/cli/clitest"
	"github.com/camtordev/camtidev/internal/execution"
	"github.com/camtordev/camtidev/internal/execution/cascade"
	"github.com/camtordev/camtidev/internal/seed"
)

const validConfig = "version: 1\nllm: {provider: openai, model: m}\n"

var supportEmail = execution.Question{ID: "env.SUPPORT_EMAIL", Kind: cascade.KindVariable, Component: "app",
	Subject: "SUPPORT_EMAIL", Error: "Error: missing required environment variable SUPPORT_EMAIL"}

func questionErr() error {
	return fmt.Errorf("cli: run pipeline: %w", errors.Join(&execution.QuestionError{Question: supportEmail},
		execution.ErrNotStarted))
}

// TestEJE04_JSONQuestionExitCode2: in non-interactive mode a needed answer ends with exit code 2 and
// the question in the JSON output (CA-EJE-04.3, unit level).
func TestEJE04_JSONQuestionExitCode2(t *testing.T) {
	h := newHarness(t)
	h.deps.Generator = &clitest.GeneratorStub{Err: questionErr(), Result: cli.GenerateResult{Workspace: "/ws"}}
	code := h.run("generate", "--path", projectWithConfig(t, validConfig), "--json")
	assert.Equal(t, cli.ExitTargetSystem, code)
	var out struct {
		Status    string               `json:"status"`
		Questions []execution.Question `json:"questions"`
		Logs      string               `json:"logs"`
	}
	require.NoError(t, json.Unmarshal(h.stdout.Bytes(), &out), h.stdout.String())
	assert.Equal(t, "needs_answer", out.Status)
	assert.Equal(t, []execution.Question{supportEmail}, out.Questions)
	assert.Contains(t, h.stderr.String(), "env.SUPPORT_EMAIL")
}

func TestGenerateTargetFailuresExitCode2(t *testing.T) {
	for name, err := range map[string]error{
		"not started": fmt.Errorf("x: %w", execution.ErrNotStarted),
		"seed failed": fmt.Errorf("x: %w", seed.ErrSeedFailed),
	} {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t)
			h.deps.Generator = &clitest.GeneratorStub{Err: err, Result: cli.GenerateResult{Workspace: "/ws"}}
			assert.Equal(t, cli.ExitTargetSystem, h.run("generate", "--path", projectWithConfig(t, validConfig)))
		})
	}
	h := newHarness(t)
	h.deps.Generator = &clitest.GeneratorStub{Err: fmt.Errorf("x: %w", execution.ErrNotStarted),
		Result: cli.GenerateResult{Workspace: "/ws"}}
	h.run("generate", "--path", projectWithConfig(t, validConfig))
	assert.Contains(t, h.stderr.String(), "/ws/execution/logs")
}

// asking is a generator that asks one question and records the answer.
type asking struct{ answer string }

func (a *asking) Generate(ctx context.Context, req cli.GenerateRequest) (cli.GenerateResult, error) {
	if req.Asker == nil {
		return cli.GenerateResult{}, &execution.QuestionError{Question: supportEmail}
	}
	ans, err := req.Asker.Ask(ctx, supportEmail)
	a.answer = ans
	return cli.GenerateResult{}, err
}

// TestEJE04_TerminalQuestion: with a terminal the question is printed with its error and the
// answer is read from the input.
func TestEJE04_TerminalQuestion(t *testing.T) {
	h := newHarness(t)
	gen := &asking{}
	h.deps.Generator = gen
	h.deps.Prompt = true
	h.deps.In = strings.NewReader("help@example.test\n")
	code := h.run("generate", "--path", projectWithConfig(t, validConfig))
	assert.Equal(t, cli.ExitOK, code, h.stderr.String())
	assert.Equal(t, "help@example.test", gen.answer)
	assert.Contains(t, h.stderr.String(), "SUPPORT_EMAIL")
	assert.Contains(t, h.stderr.String(), "missing required environment variable SUPPORT_EMAIL")

	h.deps.In = strings.NewReader("ignored\n")
	assert.Equal(t, cli.ExitTargetSystem, h.run("generate", "--path", projectWithConfig(t, validConfig), "--json"),
		"--json never asks")
}

// TestGenerateKeepRunningFlag: --keep-running reaches the generator, so the sandbox stays up for
// camtidev-replica (reduced MVP).
func TestGenerateKeepRunningFlag(t *testing.T) {
	h := newHarness(t)
	stub := &clitest.GeneratorStub{Result: cli.GenerateResult{Workspace: t.TempDir()}}
	h.deps.Generator = stub
	path := projectWithConfig(t, validConfig)
	require.Equal(t, cli.ExitOK, h.run("generate", "--path", path, "--keep-running"), h.stderr.String())
	require.Equal(t, cli.ExitOK, h.run("generate", "--path", path))
	require.Len(t, stub.Requests, 2)
	assert.True(t, stub.Requests[0].KeepRunning)
	assert.False(t, stub.Requests[1].KeepRunning)
}
