package sandbox_test

import (
	"context"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/execution/executiontest"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

// D-25: a restart keeps the container, with the files that the agent changed, and waits until it answers.
func TestEJE03_RestartKeepsTheContainer(t *testing.T) {
	cmd := &executiontest.Commander{}

	require.NoError(t, sandbox.NewCompose(cmd, "p", "", "compose.yml").Restart(context.Background(), "app", 60))

	require.Len(t, cmd.Calls, 2)
	assert.True(t, slices.Contains(cmd.Calls[0].Args, "restart"))
	assert.Subset(t, cmd.Calls[1].Args, []string{"--no-recreate", "--no-deps", "--wait", "app"})
}
