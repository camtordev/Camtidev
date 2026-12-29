package execution

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/execution/sandbox"
)

// exitStatus is the error of a command that ends with a status.
type exitStatus int

func (e exitStatus) Error() string { return fmt.Sprintf("exit status %d", int(e)) }

// ExitCode returns the status.
func (e exitStatus) ExitCode() int { return int(e) }

// crowded is a container without memory for a second copy of its application.
type crowded struct {
	status exitStatus
	verbs  []string
}

func (c *crowded) Run(_ context.Context, cmd sandbox.Cmd) (string, error) {
	if slices.Contains(cmd.Args, "exec") {
		c.verbs = append(c.verbs, "exec")
		return "", fmt.Errorf("docker: %w", c.status)
	}
	c.verbs = append(c.verbs, "run")
	return "routes", nil
}

func systemOf(cmd sandbox.Commander) *System {
	return &System{cmd: cmd, Compose: sandbox.Compose{Project: "p"}}
}

// CA-ANA-02.3: a command that reads the code and that the memory limit kills next to the application runs in a
// container of its own; any other failure is the one of the command (WorkHub-AI).
func TestANA02_3_ReadsApartWhenItDoesNotFit(t *testing.T) {
	full := &crowded{status: 137}
	out, err := systemOf(full).Read(context.Background(), "app", nil, "list")
	require.NoError(t, err)
	assert.Equal(t, "routes", out)
	assert.Equal(t, []string{"exec", "run"}, full.verbs)

	broken := &crowded{status: 1}
	_, err = systemOf(broken).Read(context.Background(), "app", nil, "list")
	require.Error(t, err)
	assert.Equal(t, []string{"exec"}, broken.verbs)
}
