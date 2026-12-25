package sandbox

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// CA-EJE-06.2: when the home page fails for a while, because it reads data that is loaded later, another path of the
// application that answers below 500 proves that it runs. An application that fails everywhere, one that is not up yet
// and one whose path the dev chose keep waiting for their own.
func TestEJE06_2_HomePageThatFailsWithoutData(t *testing.T) {
	watch := func(path string, answers map[string]int) error {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			status, ok := answers[r.URL.Path]
			if !ok {
				status = answers["*"]
			}
			w.WriteHeader(status)
		}))
		defer srv.Close()
		w := newHomeWatch(Checker{}, srv.URL, path)
		for range failedChecks - 1 {
			require.NoError(t, w.check(context.Background()))
		}
		return w.check(context.Background())
	}

	var fails *homeFails
	require.ErrorAs(t, watch("/", map[string]int{"/": 500, "*": 404}), &fails)
	assert.Equal(t, "/login", fails.Answers)
	require.ErrorAs(t, watch("/", map[string]int{"/": 500, "/login": 500, "*": 404}), &fails)
	assert.Equal(t, "/bunji-health-check", fails.Answers)
	assert.NoError(t, watch("/", map[string]int{"*": 500}))
	assert.NoError(t, watch("/", map[string]int{"/": 502, "*": 404}))
	assert.NoError(t, watch("/status", map[string]int{"/status": 500, "*": 404}))
}

// CA-EJE-06.2: an old gunicorn cuts the connection when a page fails, and the gateway says 502 for it, as when nobody
// is there. The page that the application gives for another address tells that it is up (flasky).
func TestEJE06_2_HomePageThatCutsTheConnection(t *testing.T) {
	for page, alive := range map[string]bool{"<h1>Not Found</h1>": true, "": false} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/" {
				w.WriteHeader(http.StatusBadGateway)
				return
			}
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(page))
		}))
		w := newHomeWatch(Checker{}, srv.URL, "/")
		w.times = failedChecks
		err := w.check(context.Background())
		srv.Close()
		if alive {
			var fails *homeFails
			require.ErrorAs(t, err, &fails)
			assert.Equal(t, "/login", fails.Answers)
		} else {
			assert.NoError(t, err)
		}
	}
}
