package seed

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/execution"
	"github.com/camtordev/bunji/internal/execution/executiontest"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

func webFor(t *testing.T, sys execution.System, statuses ...int) (webSystem, *executiontest.Commander) {
	t.Helper()
	var n atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(statuses[min(int(n.Add(1)), len(statuses))-1])
	}))
	t.Cleanup(srv.Close)
	sys.URL, sys.HealthURL = srv.URL, srv.URL+"/"
	sys.Compose = sandbox.Compose{Project: "p", Files: []string{"compose.yml"}}
	cmd := &executiontest.Commander{}
	return webSystem{sys: &sys, cmd: cmd,
		checker: sandbox.Checker{Client: srv.Client(), Clock: executiontest.NewClock(time.Unix(0, 0))}}, cmd
}

// HU-DAT-01: the home page has some time to recover; only one that keeps answering with a server error fails.
func TestDAT01_1_HomePageThatKeepsFailing(t *testing.T) {
	ctx := context.Background()
	recovers, _ := webFor(t, execution.System{Web: "app"}, 500, 500, 200)
	assert.False(t, recovers.Failing(ctx))
	fails, _ := webFor(t, execution.System{Web: "app"}, 500)
	assert.True(t, fails.Failing(ctx))
	notFound, _ := webFor(t, execution.System{Web: "app"}, 404)
	assert.False(t, notFound.Failing(ctx))
}

// HU-DAT-01: only the container of the application restarts, and never one that publishes the port of the system, since
// Docker would give it another.
func TestDAT01_1_RestartOfTheApplication(t *testing.T) {
	ctx := context.Background()
	closed, cmd := webFor(t, execution.System{Web: "app", Network: "p_sandbox"}, 502, 200)
	require.NoError(t, closed.Restart(ctx))
	require.Len(t, cmd.Calls, 1)
	assert.Equal(t, []string{"compose", "-p", "p", "-f", "compose.yml", "restart", "app"}, cmd.Calls[0].Args)

	behind, cmd := webFor(t, execution.System{Web: "gateway", App: "api"}, 200)
	require.NoError(t, behind.Restart(ctx))
	assert.Equal(t, "api", cmd.Calls[0].Args[len(cmd.Calls[0].Args)-1])

	direct, cmd := webFor(t, execution.System{Web: "app"}, 200)
	require.ErrorIs(t, direct.Restart(ctx), errDirectPort)
	assert.Empty(t, cmd.Calls)
}

type inFolder struct {
	System
	folder string
}

func (s inFolder) WebFolder() string { return s.folder }

// CA-DAT-02.2: a command written from the root of the project runs in the container, whose root is the folder of the
// component (Django-WebApp).
func TestDAT02_2_CommandsFromTheRootOfTheProject(t *testing.T) {
	sys := inFolder{folder: "django_web_app"}
	for command, want := range map[string]string{
		"cd django_web_app && python manage.py seed":  "python manage.py seed",
		"cd ./django_web_app; python manage.py seed":  "python manage.py seed",
		"cd django_web_app/ && python manage.py seed": "python manage.py seed",
		"cd django_web_app2 && make":                  "cd django_web_app2 && make",
		"python manage.py seed":                       "python manage.py seed",
	} {
		assert.Equal(t, want, fromFolder(sys, command))
	}
	assert.Equal(t, "cd x && y", fromFolder(inFolder{}, "cd x && y"))
}
