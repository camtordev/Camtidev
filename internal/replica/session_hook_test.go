package replica_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/replica"
)

// HU-REP-02, CA-REP-02.1: the hook of an application with the address of its database in the code gets the address of
// the database of its session, and the container still mounts nothing.
func TestREP02_1_TheHookPointsToTheDatabaseOfTheSession(t *testing.T) {
	for engine, address := range map[string]string{"mysql": "mysql://sandbox:sandbox@db:3306/",
		"postgresql": "postgresql://sandbox:sandbox@db:5432/"} {
		t.Run(engine, func(t *testing.T) {
			docker := &fakeDocker{}
			srv := httptest.NewServer(docker)
			t.Cleanup(srv.Close)
			app := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
			t.Cleanup(app.Close)
			u, err := url.Parse(app.URL)
			require.NoError(t, err)
			port, err := strconv.Atoi(u.Port())
			require.NoError(t, err)
			d, err := replica.NewDocker("tcp://" + strings.TrimPrefix(srv.URL, "http://"))
			require.NoError(t, err)
			const load = "--require /etc/bunji/sql-redirect.cjs"
			b := &replica.DockerBackend{Docker: d, Network: "net", Cloner: &fakeCloner{},
				Spec: replica.SessionSpec{Image: "sha256:web", Port: port,
					Env:      map[string]string{"BUNJI_SQL_URL": address + "app", "NODE_OPTIONS": load},
					Database: &replica.SessionDB{Service: "db", Engine: engine, Name: "app", User: "sandbox"}},
				Address: func(context.Context, string) (string, error) { return u.Hostname(), nil }}

			_, err = b.Prepare(context.Background(), replica.SessionPrefix+"00aag1")
			require.NoError(t, err)

			assert.ElementsMatch(t, []string{"BUNJI_SQL_URL=" + address + "s_00aag1", "NODE_OPTIONS=" + load},
				docker.created.Env)
			assert.Empty(t, docker.created.HostConfig.Binds)
			assert.Empty(t, docker.created.HostConfig.Mounts)
		})
	}
}
