package replica_test

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/replica"
)

var google = replica.OAuthProvider{ID: "google",
	Hosts: []string{"accounts.google.com", "oauth2.googleapis.com"},
	Routes: []replica.OAuthRoute{
		{Method: "GET", Path: "/o/oauth2/v2/auth", To: "/default/authorize"},
		{Method: "GET", Path: "/default/**"},
	}}

// oauthEnv is a replica whose app redirects to Google and whose package has the login simulator.
func oauthEnv(t *testing.T) (*env, *[]string) {
	t.Helper()
	var mu sync.Mutex
	seen := &[]string{}
	sim := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		*seen = append(*seen, r.Method+" "+r.URL.Path+"?"+r.URL.RawQuery)
		mu.Unlock()
		if r.URL.Path == "/default/authorize" {
			http.Redirect(w, r, r.URL.Query().Get("redirect_uri")+"?code=abc", http.StatusFound)
			return
		}
		http.Redirect(w, r, "http://"+r.Host+"/default/login", http.StatusFound)
	}))
	t.Cleanup(sim.Close)
	simURL, err := url.Parse(sim.URL)
	require.NoError(t, err)
	app := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://accounts.google.com/o/oauth2/v2/auth?client_id=x&redirect_uri="+
			url.QueryEscape("http://localhost:8000/auth/google/callback"), http.StatusFound)
	})
	e := newEnv(t, envOptions{upstream: app, cfg: replica.Config{PublicURL: "https://demo.example.test"},
		oauth: &replica.OAuth{Upstream: simURL, Providers: []replica.OAuthProvider{google}}})
	return e, seen
}

// TestREP09_1_LoginRedirectGoesToTheReplica covers CA-REP-09.1: a redirect of the app to Google
// points to the simulator under the domain of the replica.
func TestREP09_1_LoginRedirectGoesToTheReplica(t *testing.T) {
	e, _ := oauthEnv(t)
	c := e.session()
	resp := e.get(c, "/login/google")
	require.Equal(t, http.StatusFound, resp.StatusCode)
	loc, err := url.Parse(resp.Header.Get("Location"))
	require.NoError(t, err)
	assert.False(t, loc.IsAbs(), "a path of the replica, not another host: %s", loc)
	assert.Equal(t, replica.OAuthPath+"google/o/oauth2/v2/auth", loc.Path)
	assert.Equal(t, "x", loc.Query().Get("client_id"), "the query is kept")
}

// TestREP09_2_TheFlowStaysOnTheReplica covers CA-REP-09.2 without a browser: following the redirects,
// every request goes to the replica, the simulator answers the authorization and the browser comes
// back to the app through the replica.
func TestREP09_2_TheFlowStaysOnTheReplica(t *testing.T) {
	e, seen := oauthEnv(t)
	c := e.session()
	loc := e.get(c, "/login/google").Header.Get("Location")
	resp := e.get(c, loc)
	require.Equal(t, http.StatusFound, resp.StatusCode)
	back, err := url.Parse(resp.Header.Get("Location"))
	require.NoError(t, err)
	assert.Equal(t, "demo.example.test", back.Host, "the callback is on the public address of the replica")
	assert.Equal(t, "/auth/google/callback", back.Path)
	assert.Equal(t, "abc", back.Query().Get("code"))
	require.Len(t, *seen, 1)
	assert.Contains(t, (*seen)[0], "GET /default/authorize?")

	assert.Equal(t, http.StatusNotFound, e.get(c, replica.OAuthPath+"google/no/such/route").StatusCode,
		"only the routes of the catalog")
	assert.Equal(t, http.StatusNotFound, e.get(c, replica.OAuthPath+"github/login/oauth/authorize").StatusCode)
	inner := e.get(c, replica.OAuthPath+"google/default/x")
	assert.Equal(t, replica.OAuthPath+"google/default/login", inner.Header.Get("Location"),
		"a page of the simulator stays under the replica")
	assert.NotEqual(t, http.StatusFound, e.get(e.client(), loc).StatusCode, "only clients with a link")
}

func TestREP09_ReadOAuth(t *testing.T) {
	dir := t.TempDir()
	ps, err := replica.ReadOAuth(dir)
	require.NoError(t, err)
	assert.Empty(t, ps, "a package without logins")
	require.NoError(t, os.WriteFile(filepath.Join(dir, replica.OAuthFileName),
		[]byte(`[{"id":"google","hosts":["accounts.google.com"],"routes":[{"method":"GET","path":"/a"}]}]`), 0o600))
	ps, err = replica.ReadOAuth(dir)
	require.NoError(t, err)
	assert.Equal(t, "google", ps[0].ID)
	require.NoError(t, os.WriteFile(filepath.Join(dir, replica.OAuthFileName), []byte(`{`), 0o600))
	_, err = replica.ReadOAuth(dir)
	assert.Error(t, err)
}
