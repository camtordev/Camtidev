package introspect_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/adapters"
	"github.com/camtordev/bunji/internal/analysis/adapter"
	"github.com/camtordev/bunji/internal/analysis/introspect"
	"github.com/camtordev/bunji/internal/model"
)

const jsonRoutes = "Loading .env\nBUNJI_ROUTES " +
	`[{"method":"GET","uri":"/accounts/email/","name":"account_email","action":"allauth.account.views.EmailView",` +
	`"guards":["login_required"]},{"method":"GET","uri":"/product/{slug}/","name":"product","action":"core.views.X",` +
	`"guards":[]}]` + "\nbye\n"

func TestParseJSONRoutes(t *testing.T) {
	routes, err := introspect.ParseJSONRoutes(jsonRoutes)
	require.NoError(t, err)
	require.Len(t, routes, 2)
	assert.Equal(t, introspect.Route{Method: "GET", URI: "/accounts/email/", Name: "account_email",
		Action: "allauth.account.views.EmailView", Guards: []string{"login_required"}}, routes[0])
	for _, bad := range []string{"Traceback", "BUNJI_ROUTES [{", `BUNJI_ROUTES [{"method":"GET","uri":"x"}]`} {
		_, err := introspect.ParseJSONRoutes(bad)
		require.Error(t, err, bad)
	}
}

// CA-ANA-02.1: Django and Flask list their routes, the ones of their libraries too, with the checks of each.
func TestANA02_1_PythonFrameworksListTheirRoutes(t *testing.T) {
	list, problems := adapter.Introspections(adapters.Files())
	require.Empty(t, problems)
	for _, framework := range []string{"django", "flask"} {
		res, err := introspect.New(list, &fakeExec{out: map[string]string{"app": jsonRoutes}}, nil).Run(
			context.Background(), []introspect.Component{{Name: "app", Framework: framework}})
		require.NoError(t, err)
		require.Len(t, res.Report, 1)
		assert.Equal(t, introspect.OriginIntrospection, res.Report[0].Origin)
		assert.Contains(t, routesOf(res.Facts, model.OriginIntrospection),
			"route:GET /accounts/email/ allauth.account.views.EmailView")
		var guards []string
		for _, f := range res.Facts {
			if f.Predicate == "route.middleware" {
				guards = append(guards, f.Subject+" "+f.Value)
			}
		}
		assert.Equal(t, []string{"route:GET /accounts/email/ login_required"}, guards)
	}
}

// CA-ANA-02.3: the error of an introspection without routes ends with what the program said last.
func TestParseJSONRoutes_ErrorShowsTheEndOfTheOutput(t *testing.T) {
	_, err := introspect.ParseJSONRoutes("starting\nError: Cannot find module 'express'\n")
	require.ErrorContains(t, err, "Cannot find module 'express'")
}
