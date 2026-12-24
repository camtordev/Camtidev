package replica_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/replica"
)

// CA-REP-06.3: the replica removes at start the sessions of the process before it, and only the ones of its network.
func TestREP06_3_SweepsEarlierSessions(t *testing.T) {
	networks := map[string]string{"bunji-s-1g1": "demo_sandbox", "bunji-s-2g1": "other_sandbox"}
	var removed []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, path, _ := strings.Cut(r.URL.Path, "/containers/")
		name := strings.TrimSuffix(path, "/json")
		switch {
		case path == "json":
			assert.Contains(t, r.URL.Query().Get("filters"), "bunji.session")
			_, _ = w.Write([]byte(`[{"Id":"1","Names":["/bunji-s-1g1"]},{"Id":"2","Names":["/bunji-s-2g1"]}]`))
		case r.Method == http.MethodDelete:
			removed = append(removed, path)
			w.WriteHeader(http.StatusNoContent)
		default:
			_, _ = w.Write([]byte(`{"Name":"/` + name + `","NetworkSettings":{"Networks":{"` + networks[name] +
				`":{}}}}`))
		}
	}))
	t.Cleanup(srv.Close)
	base, err := url.Parse(srv.URL)
	require.NoError(t, err)
	b := &replica.DockerBackend{Docker: &replica.Docker{Base: base}, Network: "demo_sandbox"}

	n, err := b.Sweep(context.Background())

	require.NoError(t, err)
	assert.Equal(t, 1, n)
	require.Len(t, removed, 1)
	assert.Equal(t, "bunji-s-1g1", removed[0])
}
