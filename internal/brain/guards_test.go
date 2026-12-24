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

// A page that only the exploration saw protected has an observed guard; one whose guard is in the code keeps that one.
func TestObservedGuard(t *testing.T) {
	in := crmInput()
	in.Routes = []RouteAccess{{Route: "/clientes", LoginRequired: true}, {Route: "/login"},
		{Route: "/clientes/{id}", LoginRequired: true}}
	guards := map[string][]string{}
	for _, e := range Build(in).Edges {
		if e.Rel == RelProtectedBy {
			guards[e.From] = append(guards[e.From], e.To)
		}
	}

	assert.Equal(t, []string{"guard:login (observed)"}, guards["screen:/clientes/:id"])
	assert.NotContains(t, guards["screen:/clientes"], "guard:login (observed)")
	assert.Empty(t, guards["screen:/login"])
}
