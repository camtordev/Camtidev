package cli

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/execution"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

// E-98: a failure of the machine has its own message, with the line that shows it, and is no failure of the target
// system: it does not exit with code 2.
func TestE98_MachineFailureMessage(t *testing.T) {
	f := &sandbox.Failure{Stage: sandbox.StageBuild, Component: "app", Err: sandbox.ErrBuild}
	err := &execution.MachineError{Kind: "disk", Line: "no space left on device", Failure: f}

	got := targetError(t.TempDir(), err)

	var ue *UserError
	require.ErrorAs(t, got, &ue)
	assert.Equal(t, "cli.error.machine_disk", ue.Key)
	assert.Equal(t, []any{"no space left on device"}, ue.Args)
	assert.Equal(t, ExitUsage, ExitCodeFor(got))
	assert.ErrorIs(t, got, execution.ErrMachine)
}
