package seed_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/seed"
)

// withoutPath is a system whose shell does not find the programs of the project by their name.
type withoutPath struct{ fakeSystem }

func (w *withoutPath) Exec(ctx context.Context, comp string, env map[string]string, cmd ...string) (string, error) {
	out, err := w.fakeSystem.Exec(ctx, comp, env, cmd...)
	if script := cmd[len(cmd)-1]; strings.HasPrefix(script, "rails ") {
		return "sh: 1: rails: not found\n", errors.New("exit status 127")
	}
	return out, err
}

// CA-DAT-02.2: a command of the dev that names a program of the project alone is run with the one that the project
// brings, and only then (FitPlan).
func TestDAT02_2_CommandWithAProgramOfTheProject(t *testing.T) {
	sys := &withoutPath{}
	rep, err := seed.New(seed.Deps{}).Prepare(context.Background(),
		seed.Input{System: sys, SrcDir: t.TempDir(), Commands: []string{"node seed.js", "rails db:prepare"}})

	require.NoError(t, err)
	require.Len(t, rep.Commands, 2)
	assert.True(t, rep.Commands[1].OK)
	run := sys.shell()
	assert.Contains(t, run, "node seed.js")
	assert.Contains(t, run[len(run)-1], `PATH="$PWD/bin:`)
	assert.True(t, strings.HasSuffix(run[len(run)-1], "rails db:prepare"))
}
