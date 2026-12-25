package explore_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/model"
)

func signedIn(roles ...string) []explore.Login {
	var out []explore.Login
	for _, r := range roles {
		out = append(out, explore.Login{Role: r, OK: r != "failed", Page: "/login", URL: "/home?x=1"})
	}
	return out
}

// CA-REV-03.1: two roles that see the same everywhere are a doubt; with one difference, few routes or a login that
// failed, they are not.
func TestREV03_1_RolesThatSeeTheSame(t *testing.T) {
	report := func(last explore.Access, routes int, roles ...string) explore.Report {
		rep := explore.Report{Logins: signedIn(roles...)}
		for i := range routes {
			second := explore.AccessAllowed
			if i == routes-1 {
				second = last
			}
			rep.Routes = append(rep.Routes, explore.RouteReport{Access: map[string]explore.Access{
				roles[0]: explore.AccessAllowed, roles[1]: second}})
		}
		return rep
	}
	assert.Equal(t, [][2]string{{"admin", "customer"}},
		report(explore.AccessAllowed, 5, "customer", "admin").RolesAlike())
	assert.Empty(t, report(explore.AccessDenied, 9, "customer", "admin").RolesAlike())
	assert.Empty(t, report(explore.AccessAllowed, 4, "customer", "admin").RolesAlike())
	assert.Empty(t, report(explore.AccessAllowed, 9, "failed", "admin").RolesAlike())
}

// CA-REV-03.1: the pages without a way from the home page, the login or the page after it.
func TestREV03_1_PagesWithoutAWay(t *testing.T) {
	rep := explore.Report{Logins: signedIn("admin")}
	var m model.Model
	for _, route := range []string{"/login", "/home", "/clients", "/clients/{id}", "/lost", "/lost/{id}", "/hidden"} {
		access := explore.AccessAllowed
		if route == "/hidden" {
			access = explore.AccessDenied
		}
		rep.Routes = append(rep.Routes, explore.RouteReport{Route: route,
			Access: map[string]explore.Access{"admin": access}})
		m.Screens = append(m.Screens, model.Screen{ID: route, Route: route, Method: "GET"})
		m.States = append(m.States, model.State{ID: "s" + route, Screen: route})
	}
	rep.Routes = append(rep.Routes, explore.RouteReport{Route: "/withheld",
		Access: map[string]explore.Access{"admin": explore.AccessAllowed}})
	for _, w := range [][2]string{{"/home", "/clients"}, {"/clients", "/clients/{id}"}, {"/clients/{id}", "/clients"},
		{"/lost", "/lost/{id}"}} {
		m.Transitions = append(m.Transitions, model.Transition{From: "s" + w[0], To: "s" + w[1]})
	}

	assert.Equal(t, []string{"/lost", "/lost/{id}"}, rep.NoWay(m))
}

// CA-REV-03.1: an area whose routes are denied to every role needs a test user of another role.
func TestREV03_1_AreaOfAnotherRole(t *testing.T) {
	rep := explore.Report{Logins: signedIn("user")}
	add := func(access explore.Access, routes ...string) {
		for _, route := range routes {
			rep.Routes = append(rep.Routes, explore.RouteReport{Route: route,
				Access: map[string]explore.Access{"user": access}})
		}
	}
	add(explore.AccessDenied, "/staff/home", "/staff/leave", "/staff/{id}", "/shop/a", "/shop/b", "/shop/c", "/one/x")
	add(explore.AccessAllowed, "/shop", "/")

	assert.Equal(t, []string{"/staff"}, rep.Areas())
	rep.Logins = signedIn("failed")
	assert.Empty(t, rep.Areas(), "nobody signed in")
}
