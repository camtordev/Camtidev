package replica_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/replica"
)

// CA-REP-11.2: a session container has exactly the resolvers of the package, so nobody can point it elsewhere.
func TestREP11_2_GuardChecksTheResolvers(t *testing.T) {
	docker := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusCreated)
	}))
	t.Cleanup(docker.Close)
	up, err := url.Parse(docker.URL)
	require.NoError(t, err)
	simulators := []string{"10.78.9.2"}
	for _, c := range []struct {
		allowed, asked []string
		status         int
	}{
		{simulators, simulators, http.StatusCreated},
		{simulators, nil, http.StatusForbidden},
		{simulators, []string{"10.78.9.2", "8.8.8.8"}, http.StatusForbidden},
		{nil, []string{"8.8.8.8"}, http.StatusForbidden},
	} {
		guard, err := replica.NewDockerGuard(replica.GuardConfig{Upstream: up, Images: []string{guardImage},
			ExecPrefix: "bunji-demo-db-", Network: "bunji-demo_default", DNS: c.allowed})
		require.NoError(t, err)
		srv := httptest.NewServer(guard)
		spec := hardened()
		spec.HostConfig.DNS = c.asked
		body, err := json.Marshal(spec)
		require.NoError(t, err)

		assert.Equal(t, c.status, create(t, srv, "bunji-s-abc", body), "%v for %v", c.asked, c.allowed)
		srv.Close()
	}
}
