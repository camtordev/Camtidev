package sandbox

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// CA-EJE-06.2: an application answers when it sends to an address that is not its own or goes round, and not when it
// sends to a page of its own that fails.
func TestEJE06_2_RedirectionsOfTheApplication(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		to := map[string]string{
			"/fixed": "http://localhost:1/signin", "/round": "/round", "/bad": "/fails", "/good": "/x",
		}
		switch next, ok := to[r.URL.Path]; {
		case ok:
			http.Redirect(w, r, next, http.StatusFound)
		case r.URL.Path == "/fails":
			w.WriteHeader(http.StatusInternalServerError)
		}
	}))
	defer server.Close()
	for path, want := range map[string]int{"/fixed": 302, "/round": 302, "/bad": 500, "/good": 200} {
		got, err := probe(t.Context(), &http.Client{}, server.URL+path)
		require.NoError(t, err, path)
		assert.Equal(t, want, got, path)
	}
}
