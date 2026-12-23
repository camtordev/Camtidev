package sandbox_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/execution/executiontest"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

// composeWarning is what docker compose writes to stderr for a compose file with the obsolete version key, as in
// the flasky project; the output of the commands joins it to stdout.
const composeWarning = `time="2026-12-23T13:34:04Z" level=warning msg="/src/docker-compose.yml: the attribute ` +
	"`version`" + ` is obsolete, it will be ignored, please remove it to avoid potential confusion"`

// HU-EJE-01: a Compose warning is neither a service nor a stopped container. Before, each of its words became a
// service with its own log file, and Exited reported the words as stopped containers.
func TestEJE01_ComposeWarningsAreNotServices(t *testing.T) {
	cmd := &executiontest.Commander{Respond: func(c sandbox.Cmd) (string, error) {
		for _, a := range c.Args {
			if a == "--services" || a == "--status" {
				return composeWarning + "\nflasky\nmysql\n", nil
			}
		}
		return "", nil
	}}
	c := sandbox.NewCompose(cmd, "p", t.TempDir(), "compose.yml")

	services, err := c.Services(context.Background())
	require.NoError(t, err)
	assert.Equal(t, []string{"flasky", "mysql"}, services)
	assert.ErrorIs(t, c.Exited(context.Background()), sandbox.ErrExited, "the real names still count")

	cmd.Respond = func(sandbox.Cmd) (string, error) { return composeWarning + "\n", nil }
	assert.NoError(t, c.Exited(context.Background()), "a warning alone is no stopped container")
}
