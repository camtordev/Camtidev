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
