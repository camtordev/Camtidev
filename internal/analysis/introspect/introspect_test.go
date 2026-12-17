package introspect_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/adapters"
	"github.com/camtordev/bunji/internal/analysis"
	"github.com/camtordev/bunji/internal/analysis/adapter"
	"github.com/camtordev/bunji/internal/analysis/introspect"
	"github.com/camtordev/bunji/internal/model"
)

// routeList is the output of php artisan route:list --json of a small Laravel app, after a notice.
const routeList = `Deprecated: something on line 3
[{"domain":null,"method":"GET|HEAD","uri":"\/","name":null,"action":"Closure","middleware":["web"]},` +
	`{"domain":null,"method":"GET|HEAD","uri":"customers","name":"customers.index",` +
	`"action":"App\\Http\\Controllers\\CustomerController@index","middleware":["web","auth"]},` +
	`{"domain":null,"method":"POST","uri":"customers","name":"customers.store",` +
	`"action":"App\\Http\\Controllers\\CustomerController@store","middleware":["web","auth"]},` +
	`{"domain":null,"method":"PUT|PATCH","uri":"customers\/{customer}","name":"customers.update",` +
	`"action":"App\\Http\\Controllers\\CustomerController@update","middleware":["web","auth"]},` +
	`{"domain":null,"method":"GET|HEAD","uri":"dashboard","name":"dashboard",` +
	`"action":"App\\Http\\Controllers\\DashboardController","middleware":["web","auth","role:admin"]}]`

// fakeExec answers the commands of each component; a missing component fails.
type fakeExec struct {
	out   map[string]string
	calls []string
}

func (f *fakeExec) Exec(_ context.Context, component string, _ map[string]string, command ...string) (string, error) {
	f.calls = append(f.calls, component+": "+strings.Join(command, " "))
	out, ok := f.out[component]
	if !ok {
		return "PHP Fatal error: Class not found", errors.New("exit status 255")
	}
	return out, nil
}

func embedded(t *testing.T) []adapter.Adapter {
	t.Helper()
	list, problems := adapter.Load(adapters.Files())
	require.Empty(t, problems)
	return list
}

func routesOf(facts []analysis.Fact, origin model.Origin) []string {
	var out []string
	for _, f := range facts {
		if f.Predicate == "route" && f.Origin == origin {
			out = append(out, f.Subject+" "+f.Value)
		}
	}
	return out
}

func TestParseLaravelRoutes(t *testing.T) {
	routes, err := introspect.ParseLaravelRoutes(routeList)
	require.NoError(t, err)
	require.Len(t, routes, 5)
	assert.Equal(t, introspect.Route{Method: "GET", URI: "/", Action: "Closure", Middleware: []string{"web"}},
		routes[0])
	assert.Equal(t, "PUT", routes[3].Method)
	assert.Equal(t, "/customers/{customer}", routes[3].URI)
	assert.Equal(t, "DashboardController", routes[4].Action, "an invokable controller has no method")
	assert.Equal(t, []string{"web", "auth", "role:admin"}, routes[4].Middleware)

	old, err := introspect.ParseLaravelRoutes(
		`[{"method":"GET|HEAD","uri":"a","action":"X@y","middleware":"web,auth"}]`)
	require.NoError(t, err)
	assert.Equal(t, []string{"web", "auth"}, old[0].Middleware, "older versions give one text")

	_, err = introspect.ParseLaravelRoutes("Could not open input file: artisan")
	require.Error(t, err)
	_, err = introspect.ParseLaravelRoutes("[{broken")
	require.Error(t, err)
}

// T-ANA-02.1: every route listed by the framework becomes a route with method, URI, middleware and controller,
// with origin introspection and evidence in its output.
func TestANA02_1_IntrospectionListsAllRoutes(t *testing.T) {
	exec := &fakeExec{out: map[string]string{"web": routeList}}
	res, err := introspect.New(embedded(t), exec, nil).Run(context.Background(),
		[]introspect.Component{{Name: "web", Framework: "laravel"}, {Name: "db"}})
	require.NoError(t, err)
	assert.Equal(t, []string{"web: php artisan route:list --json"}, exec.calls, "only the component with a rule runs")
	routes := routesOf(res.Facts, model.OriginIntrospection)
	assert.Len(t, routes, 5, "as many routes as route:list lists")
	assert.Contains(t, routes, "route:POST /customers CustomerController@store")
	last := res.Facts[len(res.Facts)-1]
	assert.Equal(t, analysis.Fact{Subject: "route:GET /dashboard", Predicate: "route.middlewares",
		Value: "web,auth,role:admin", Origin: model.OriginIntrospection, Evidence: last.Evidence}, last)
	require.Len(t, res.Outputs, 1)
	assert.Equal(t, "introspection/web-routes.json", res.Outputs[0].Name)
	assert.Equal(t, []introspect.ComponentReport{{Component: "db", Origin: introspect.OriginStatic},
		{Component: "web", Framework: "laravel", Origin: introspect.OriginIntrospection, Routes: 5}}, res.Report)
	for _, f := range res.Facts {
		require.Len(t, f.Evidence, 1)
		assert.Equal(t, model.EvidenceIntrospection, f.Evidence[0].Kind)
	}
}

// T-ANA-02.1: the facts reach the model and their evidence resolves in the evidence folder.
func TestANA02_1_RoutesReachTheModel(t *testing.T) {
	res, err := introspect.New(embedded(t), &fakeExec{out: map[string]string{"web": routeList}}, nil).Run(
		context.Background(), []introspect.Component{{Name: "web", Framework: "laravel"}})
	require.NoError(t, err)
	dir := t.TempDir()
	for _, o := range res.Outputs {
		path := filepath.Join(dir, filepath.FromSlash(o.Name))
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o750))
		require.NoError(t, os.WriteFile(path, o.Data, 0o600))
	}
	in := model.Input{AnalysisKey: "k"}
	claims, skipped := analysis.ToModel(res.Facts, &in.Entities)
	assert.Zero(t, skipped)
	in.Claims = claims
	b, err := model.NewBuilder()
	require.NoError(t, err)
	m, err := b.Build(context.Background(), in)
	require.NoError(t, err)
	n := 0
	for _, f := range m.Facts {
		if f.Predicate == "route" {
			n++
			assert.Equal(t, model.ConfidenceHigh, f.Confidence)
		}
	}
	assert.Equal(t, 5, n, "as many routes in the model as route:list lists")
	assert.Len(t, m.Screens, 5)
	id := model.ScreenID("/customers/{id}", "PUT")
	for _, s := range m.Screens {
		if s.ID == id {
			assert.Equal(t, model.VisibilityHidden, s.Visibility, "not seen by the exploration")
			assert.Len(t, s.Facts, 3, "route, name and middlewares")
		}
	}
	require.NoError(t, model.VerifyEvidence(context.Background(), m, model.Resources{EvidenceDir: dir}))
}

// T-ANA-02.2: a framework without introspection keeps its static routes; nothing runs.
func TestANA02_2_NoIntrospectionKeepsStatic(t *testing.T) {
	exec := &fakeExec{}
	res, err := introspect.New(embedded(t), exec, nil).Run(context.Background(),
		[]introspect.Component{{Name: "api", Framework: "spring"}})
	require.NoError(t, err)
	assert.Empty(t, exec.calls)
	assert.Empty(t, res.Facts)
	assert.Equal(t, []introspect.ComponentReport{{Component: "api", Framework: "spring",
		Origin: introspect.OriginStatic}}, res.Report)
}

// T-ANA-02.3: a failed command is logged and reported; the run goes on with the static routes.
func TestANA02_3_FailureIsLogged(t *testing.T) {
	var log bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&log, nil))
	res, err := introspect.New(embedded(t), &fakeExec{}, logger).Run(context.Background(),
		[]introspect.Component{{Name: "web", Framework: "laravel"}})
	require.NoError(t, err)
	assert.Empty(t, res.Facts)
	require.Len(t, res.Report, 1)
	assert.Equal(t, introspect.OriginStatic, res.Report[0].Origin)
	assert.Contains(t, res.Report[0].Error, "exit status 255")
	assert.Contains(t, log.String(), "introspection failed, keeping the static routes")
}

func TestUnknownParserIsReported(t *testing.T) {
	list := []adapter.Adapter{{ID: "x", Frameworks: []string{"spring"},
		Introspection: &adapter.Introspection{Endpoint: "/actuator/mappings", Parser: "spring-mappings"}}}
	res, err := introspect.New(list, &fakeExec{}, nil).Run(context.Background(),
		[]introspect.Component{{Name: "api", Framework: "spring"}})
	require.NoError(t, err)
	assert.Equal(t, introspect.OriginStatic, res.Report[0].Origin)
	assert.Contains(t, res.Report[0].Error, "not supported")
}

func TestCancelledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := introspect.New(nil, &fakeExec{}, nil).Run(ctx, []introspect.Component{{Name: "web"}})
	require.ErrorIs(t, err, context.Canceled)
}
