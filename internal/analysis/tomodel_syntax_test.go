package analysis_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/camtordev/bunji/internal/analysis"
	"github.com/camtordev/bunji/internal/model"
)

// The parameters of every supported stack become {id}, the pattern the exploration and the model use. Before, only
// {x} did: F-DEMO had /clientes/:id and /clientes/{id} as two screens and a false "unreachable" pending item.
func TestRoutePatternEverySyntax(t *testing.T) {
	for uri, want := range map[string]string{
		"/clientes/:id":                "/clientes/{id}",
		"/clientes/:id/editar":         "/clientes/{id}/editar",
		"/articles/:slug?":             "/articles/{id}",
		"/user/<username>":             "/user/{id}",
		"/book/<int:pk>":               "/book/{id}",
		"/post/<path:rest>":            "/post/{id}",
		"/blog/[slug]":                 "/blog/{id}",
		"/docs/[...parts]":             "/docs/{id}",
		"/files/*path":                 "/files/{id}",
		"/customers/{customer}/edit":   "/customers/{id}/edit",
		"/clientes/nuevo":              "/clientes/nuevo",
		"/admin:settings":              "/admin:settings",
		"/a/b:c/<not a param>/[x y]/*": "/a/b:c/<not a param>/[x y]/*",
		"/time/12:30":                  "/time/12:30",
	} {
		assert.Equal(t, want, analysis.RoutePattern(uri), uri)
	}
}

// The model gets one screen for a route the code writes as /clientes/:id and the exploration found as
// /clientes/{id}, and the routes with parameters are not handed to the exploration to visit literally.
func TestRouteSyntaxGivesOneScreenAndNoLiteralVisit(t *testing.T) {
	m := &model.Model{Screens: []model.Screen{{ID: model.ScreenID("/clientes/{id}", "GET"), Route: "/clientes/{id}",
		Method: "GET"}}}
	facts := []analysis.Fact{
		{Subject: "route:GET /clientes/:id", Predicate: "route", Value: "GET /clientes/:id"},
		{Subject: "route:GET /clientes/nuevo", Predicate: "route", Value: "GET /clientes/nuevo"},
		{Subject: "route:GET /user/<username>", Predicate: "route", Value: "GET /user/<username>"},
	}
	analysis.ToModel(facts, m)
	var routes []string
	for _, s := range m.Screens {
		routes = append(routes, s.Route)
	}
	assert.ElementsMatch(t, []string{"/clientes/{id}", "/clientes/nuevo", "/user/{id}"}, routes)
	assert.Equal(t, []string{"/clientes/nuevo"}, analysis.DeclaredPaths(facts))
}
