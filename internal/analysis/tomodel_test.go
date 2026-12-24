package analysis_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/analysis"
	"github.com/camtordev/bunji/internal/model"
)

func TestRoutePattern(t *testing.T) {
	assert.Equal(t, "/", analysis.RoutePattern("/"))
	assert.Equal(t, "/customers", analysis.RoutePattern("customers"))
	assert.Equal(t, "/customers/{id}/edit", analysis.RoutePattern("/customers/{customer}/edit"))
	assert.Equal(t, "/posts/{id}", analysis.RoutePattern("posts/{slug?}"))
	assert.Equal(t, "/reset/{id}/done", analysis.RoutePattern("/reset/{uid}-{token}/done"))
}

// T-ANA-02.2: the routes of the static analysis reach the model with their origin; an explored screen is
// reused and a route the exploration did not show is a hidden screen.
func TestANA02_2_StaticRoutesKeepTheirOrigin(t *testing.T) {
	ev := []model.Evidence{{Kind: model.EvidenceCode, Ref: "routes/web.php:3"}}
	facts := []analysis.Fact{
		{Subject: "route:GET /customers", Predicate: "route", Value: "CustomerController@index",
			Origin: model.OriginStatic, Evidence: ev},
		{Subject: "route:POST /customers/{customer}", Predicate: "route", Value: "CustomerController@update",
			Origin: model.OriginStatic, Evidence: ev},
		{Subject: "field:StoreCustomer.email", Predicate: "rule:email", Origin: model.OriginStatic, Evidence: ev},
	}
	explored := model.ScreenID("/customers", "GET")
	entities := model.Model{Screens: []model.Screen{{ID: explored, Route: "/customers", Method: "GET",
		TechStatus: model.TechOK, Visibility: model.VisibilityVisible}}}
	claims, skipped := analysis.ToModel(facts, &entities)
	assert.Equal(t, 1, skipped, "a field fact has no entity yet")
	require.Len(t, claims, 2)
	assert.Equal(t, explored, claims[0].Subject)
	assert.Equal(t, model.OriginStatic, claims[0].Origin)
	require.Len(t, entities.Screens, 2)
	assert.Equal(t, model.Screen{ID: model.ScreenID("/customers/{id}", "POST"), Route: "/customers/{id}",
		Method: "POST", TechStatus: model.TechOK, Visibility: model.VisibilityHidden}, entities.Screens[1])
	assert.Equal(t, model.VisibilityVisible, entities.Screens[0].Visibility, "the explored screen is unchanged")
}
