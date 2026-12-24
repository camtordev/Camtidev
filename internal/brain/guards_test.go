package brain

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// The middleware that protects a route is told apart from the rest of the list, by alias or by class: pingcrm lists the
// class of the session guard, and none of its screens appeared as protected.
func TestAccessGuardsOfAMiddlewareList(t *testing.T) {
	assert.Equal(t, []string{"Authenticate"}, accessGuards(`web,Illuminate\Auth\Middleware\Authenticate`))
	assert.Equal(t, []string{"auth:sanctum", "role:admin", "can:update"},
		accessGuards("api, auth:sanctum, role:admin, can:update, throttle:60"))
	assert.Empty(t, accessGuards(`web,guest,App\Http\Middleware\RedirectIfAuthenticated`))
	assert.Empty(t, accessGuards(""))
}
