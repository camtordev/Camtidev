package explore_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/camtordev/bunji/internal/execution"
	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/explore"
)

// D-18: the browser of a closed sandbox goes through the gateway and opens the host address; an open compose project
// keeps the direct way.
func TestEJE09_TargetOfAClosedSandboxUsesTheGatewayAsProxy(t *testing.T) {
	rc := recipe.Recipe{Components: []recipe.Component{{Name: "app", Port: 8000}}}
	closed := explore.TargetOf(&execution.System{Project: "bunji-x", URL: "http://127.0.0.1:32768", Web: "app",
		Network: "bunji-x_sandbox"}, rc)
	assert.Equal(t, "http://gateway:80", closed.Proxy)
	assert.Equal(t, "http://127.0.0.1:32768", closed.HostURL)

	open := explore.TargetOf(&execution.System{Project: "bunji-x", URL: "http://127.0.0.1:1", Web: "app"}, rc)
	assert.Empty(t, open.Proxy)
}
