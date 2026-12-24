//go:build integration

package execution_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/execution/executiontest"
)

// backendHealth asks the backend from inside the frontend container, by service name, with bash.
const backendHealth = `exec 3<>/dev/tcp/backend/8080; ` +
	`printf 'GET /api/health HTTP/1.0\r\nHost: backend\r\n\r\n' >&3; cat <&3`

// TestEJE02_3_FrontendReachesBackend: F-RS builds two components that talk to each other. The
// Maven build cannot run in the cloud session (BL-002); this test runs in CI.
func TestEJE02_3_FrontendReachesBackend(t *testing.T) {
	eng := newEngine(t)
	p := project(t, executiontest.Fixture(t, "f-rs"), "eje0203rs")
	plan, sys := run(t, eng, p)
	require.Len(t, plan.Recipe.Components, 2)
	assert.Equal(t, "gateway", sys.Web) // HU-EJE-08 puts the gateway in front of both (BL-010)
	out, err := sys.Exec(ctx(t), "frontend", nil, "bash", "-c", backendHealth)
	require.NoError(t, err, out)
	assert.Contains(t, out, "200")
	assert.Contains(t, out, `"service":"f-rs-backend"`)
	require.NoError(t, eng.Stop(ctx(t), sys))
}
