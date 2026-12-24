package sandbox_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/execution/executiontest"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

// CA-EJE-06.1: the containers of a healthy system restart if they fail; the warnings of Compose are not container IDs.
func TestEJE06_1_HealthySystemRestartsItsContainers(t *testing.T) {
	id := strings.Repeat("ab12", 16)
	cmd := &executiontest.Commander{Respond: func(c sandbox.Cmd) (string, error) {
		if slices.Contains(c.Args, "ps") {
			return "time=\"x\" level=warning msg=\"obsolete\"\n" + id + "\n", nil
		}
		return "", nil
	}}

	require.NoError(t, sandbox.NewCompose(cmd, "p", "", "compose.yml").KeepAlive(context.Background()))

	require.Len(t, cmd.Calls, 2)
	assert.Equal(t, []string{"update", "--restart", "on-failure:20", id}, cmd.Calls[1].Args)
}

// CA-EJE-07.1: a background process keeps its own policy, which also restarts it when it ends well: the queue worker of
// Laravel does, and with the policy of the other containers it never came back.
func TestEJE07_1_KeepAliveLeavesTheProcesses(t *testing.T) {
	const id = "0123456789ab"
	var asked []string
	cmd := &executiontest.Commander{Respond: func(c sandbox.Cmd) (string, error) {
		switch {
		case slices.Contains(c.Args, "ps"):
			asked = c.Args[slices.Index(c.Args, "-q"):]
			return id + "\n", nil
		case slices.Contains(c.Args, "config"):
			return "app\ndb\nproc-queue\n", nil
		}
		return "", nil
	}}

	require.NoError(t, sandbox.NewCompose(cmd, "p", "", "compose.yml").KeepAlive(context.Background(), "proc-queue"))

	assert.Equal(t, []string{"-q", "app", "db"}, asked)
}
