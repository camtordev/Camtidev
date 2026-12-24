package brain

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/camtordev/bunji/internal/model"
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

// A guard of what is sent to the address of a page says its method, unless the page has it too: anybody can read the
// articles that only a user can write.
func TestGuardOfAnotherMethod(t *testing.T) {
	m := &model.Model{}
	add := func(method, route, guard string) {
		id := method + route
		s := model.Screen{ID: id, Method: method, Route: route}
		if guard != "" {
			m.Facts = append(m.Facts, model.Fact{ID: "f" + id, Subject: id,
				Predicate: "route.middleware", Value: guard})
			s.Facts = []string{"f" + id}
		}
		m.Screens = append(m.Screens, s)
	}
	add("POST", "/articles", "auth")
	add("GET", "/articles", "")
	add("POST", "/profile", "auth")
	add("GET", "/profile", "auth")
	add("DELETE", "/articles/{id}", "auth")

	guards := map[string][]string{}
	for _, e := range Build(Input{Model: m}).Edges {
		if e.Rel == RelProtectedBy {
			guards[e.From] = append(guards[e.From], e.To)
		}
	}

	assert.Equal(t, map[string][]string{"screen:/articles": {"guard:auth (POST)"}, "screen:/profile": {"guard:auth"},
		"screen:/articles/:id": {"guard:auth"}}, guards)
}
