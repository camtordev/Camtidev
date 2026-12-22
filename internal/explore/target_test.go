package explore_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/camtordev/bunji/internal/execution"
	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/explore"
)

// TestEJE09_TargetOfJoinsTheNetworkOfTheSandbox: the browser joins the closed network of an isolated sandbox and
// the default network of a compose project otherwise (HU-EJE-09).
func TestEJE09_TargetOfJoinsTheNetworkOfTheSandbox(t *testing.T) {
	rc := recipe.Recipe{Components: []recipe.Component{{Name: "app", Port: 3000}}}
	open := explore.TargetOf(&execution.System{Project: "bunji-x", URL: "http://127.0.0.1:1", Web: "app"}, rc)
	assert.Equal(t, "bunji-x_default", open.Network)
	assert.Empty(t, open.Entry)
	assert.Equal(t, "http://app:3000", open.InternalURL)

	closed := explore.TargetOf(&execution.System{Project: "bunji-x", URL: "http://127.0.0.1:1", Web: "app",
		Network: "bunji-x_sandbox"}, rc)
	assert.Equal(t, "bunji-x_sandbox", closed.Network)
	assert.Equal(t, "bunji-x_edge", closed.Entry, "the closed network cannot publish the port of the browser")
}
