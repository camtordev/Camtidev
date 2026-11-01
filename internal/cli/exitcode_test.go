package cli_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/camtordev/camtidev/internal/cli"
	"github.com/camtordev/camtidev/internal/cli/clitest"
)

func TestExitCodeFor(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want cli.ExitCode
	}{
		{"T-CLI-05.2-U success", nil, cli.ExitOK},
		{"T-CLI-05.2-U usage error", fmt.Errorf("bad flag: %w", cli.ErrUsage), cli.ExitUsage},
		{"T-CLI-05.2-U not implemented is a usage error", cli.ErrNotImplemented, cli.ExitUsage},
		{"T-CLI-05.2-U target system failure", fmt.Errorf("start: %w", cli.ErrTargetSystem), cli.ExitTargetSystem},
		{"T-CLI-05.2-U budget exhausted", fmt.Errorf("llm: %w", cli.ErrBudgetExhausted), cli.ExitBudgetExhausted},
		{"T-CLI-05.2-U budget wins over target", errors.Join(cli.ErrTargetSystem, cli.ErrBudgetExhausted),
			cli.ExitBudgetExhausted},
		{"T-CLI-05.2-U user error keeps its cause", &cli.UserError{Key: "k", Err: cli.ErrTargetSystem},
			cli.ExitTargetSystem},
		{"T-CLI-05.2-U unclassified error", errors.New("boom"), cli.ExitUsage},
		{"T-CLI-05.2-U canceled context", context.Canceled, cli.ExitUsage},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, cli.ExitCodeFor(tc.err))
		})
	}
}

func TestExitCodeValues(t *testing.T) {
	assert.Equal(t, 0, int(cli.ExitOK))
	assert.Equal(t, 1, int(cli.ExitUsage))
	assert.Equal(t, 2, int(cli.ExitTargetSystem))
	assert.Equal(t, 3, int(cli.ExitBudgetExhausted))
}

func TestRunExitCodes(t *testing.T) {
	tests := []struct {
		name   string
		status cli.StatusSource
		cost   cli.CostSource
		args   []string
		want   cli.ExitCode
	}{
		{"T-CLI-05.2-U status succeeds", clitest.StatusStub{Run: sampleRun()}, nil, []string{"status"}, cli.ExitOK},
		{"T-CLI-05.2-U unknown flag", nil, nil, []string{"status", "--nope"}, cli.ExitUsage},
		{"T-CLI-05.2-U unknown command", nil, nil, []string{"nope"}, cli.ExitUsage},
		{"T-CLI-05.2-U unexpected argument", nil, nil, []string{"cost", "extra"}, cli.ExitUsage},
		{"T-CLI-05.2-U unknown language", nil, nil, []string{"--lang", "xx", "status"}, cli.ExitUsage},
		{"T-CLI-05.2-U generate not implemented", nil, nil, []string{"generate"}, cli.ExitUsage},
		{"T-CLI-05.2-U no run recorded", nil, nil, []string{"status"}, cli.ExitUsage},
		{"T-CLI-05.2-U target system failure", clitest.StatusStub{Err: fmt.Errorf("x: %w", cli.ErrTargetSystem)},
			nil, []string{"status"}, cli.ExitTargetSystem},
		{"T-CLI-05.2-U budget exhausted", nil, clitest.CostStub{Err: fmt.Errorf("x: %w", cli.ErrBudgetExhausted)},
			[]string{"cost"}, cli.ExitBudgetExhausted},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t)
			h.deps.Status, h.deps.Cost = tc.status, tc.cost
			assert.Equal(t, tc.want, h.run(tc.args...), h.stderr.String())
			if tc.want != cli.ExitOK {
				assert.NotEmpty(t, h.stderr.String(), "a failure must explain itself")
			}
		})
	}
}

func TestNotImplementedCommands(t *testing.T) {
	for _, name := range []string{"init", "generate", "review", "package"} {
		t.Run("T-CLI-05.2-U "+name, func(t *testing.T) {
			h := newHarness(t)
			assert.Equal(t, cli.ExitUsage, h.run(name))
			assert.Contains(t, h.stderr.String(), name)
			assert.Empty(t, h.stdout.String())
		})
	}
}
