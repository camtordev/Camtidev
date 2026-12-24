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

const ginOutput = `[GIN-debug] [WARNING] Running in "debug" mode. Switch to "release" mode in production.
[GIN-debug] POST   /api/users/               --> example.com/app/users.UsersRegistration (3 handlers)
[GIN-debug] GET    /api/articles/:slug       --> example.com/app/articles.ArticleRetrieve (4 handlers)
[GIN-debug] HEAD   /static/*filepath         --> gin.(*RouterGroup).createStaticHandler (3 handlers)
[GIN-debug] [ERROR] listen tcp :8080: bind: address already in use
`

// CA-ANA-02.1: the routes that Gin prints when it starts are its routes; the warnings are not.
func TestANA02_1_GinRoutes(t *testing.T) {
	routes, err := introspect.ParseGinRoutes(ginOutput)
	require.NoError(t, err)
	assert.Equal(t, []introspect.Route{
		{Method: "POST", URI: "/api/users/", Action: "users.UsersRegistration"},
		{Method: "GET", URI: "/api/articles/:slug", Action: "articles.ArticleRetrieve"},
	}, routes)

	_, err = introspect.ParseGinRoutes("no running Gin program\n")
	require.Error(t, err)
}

// CA-ANA-02.1: Rails, Express and Gin have an introspection whose parser exists and reads the output of its script.
func TestANA02_1_OtherFrameworksListTheirRoutes(t *testing.T) {
	list, problems := adapter.Introspections(adapters.Files())
	require.Empty(t, problems)
	const gin = "route:GET /api/articles/:slug articles.ArticleRetrieve"
	const script = "route:GET /accounts/email/ allauth.account.views.EmailView"
	for framework, c := range map[string]struct{ output, route string }{
		"rails": {jsonRoutes, script}, "express": {jsonRoutes, script}, "gin": {ginOutput, gin},
	} {
		res, err := introspect.New(list, &fakeExec{out: map[string]string{"app": c.output}}, nil).Run(
			context.Background(), []introspect.Component{{Name: "app", Framework: framework}})
		require.NoError(t, err)
		require.Len(t, res.Report, 1, framework)
		assert.Equal(t, introspect.OriginIntrospection, res.Report[0].Origin, framework)
		assert.Contains(t, routesOf(res.Facts, model.OriginIntrospection), c.route, framework)
	}
}
