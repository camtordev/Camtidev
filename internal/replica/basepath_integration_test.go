//go:build integration

package replica_test

import (
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/replica"
)

// T-EMP-04.1: behind a reverse proxy that forwards /demo, the token link, the redirects, the cookies and the
// links of the pages stay under /demo.
func TestEMP04_1_ReplicaUnderBasePath(t *testing.T) {
	app := http.NewServeMux()
	app.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = io.WriteString(w, `<html><head></head><body><a href="/customers">Clientes</a>`+
			`<form action="/login"></form><img src="//cdn.test/x.png"></body></html>`)
	})
	app.HandleFunc("/customers", func(w http.ResponseWriter, _ *http.Request) {
		http.SetCookie(w, &http.Cookie{Name: "app", Value: "1", Path: "/"})
		w.Header().Set("Content-Type", "text/html")
		_, _ = io.WriteString(w, "<html><body>Lista</body></html>")
	})
	app.HandleFunc("/login", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/", http.StatusFound)
	})
	e := newEnv(t, envOptions{cfg: replica.Config{PublicURL: "https://cliente.test/demo"}, upstream: app})

	target, err := url.Parse(e.server.URL)
	require.NoError(t, err)
	front := http.NewServeMux()
	front.Handle("/demo/", httputil.NewSingleHostReverseProxy(target))
	proxy := httptest.NewServer(front)
	t.Cleanup(proxy.Close)
	jar, err := cookiejar.New(nil)
	require.NoError(t, err)
	c := &http.Client{Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	_, secret := e.token("cliente")

	resp, err := c.Get(proxy.URL + "/demo" + replica.EnterPath + "?token=" + url.QueryEscape(secret))
	require.NoError(t, err)
	_ = resp.Body.Close()
	require.Equal(t, http.StatusSeeOther, resp.StatusCode)
	assert.Regexp(t, `^/demo/`, resp.Header.Get("Location"))
	for _, ck := range resp.Cookies() {
		assert.Equal(t, "/demo/", ck.Path)
	}

	page := fetch(t, c, proxy.URL+"/demo/")
	assert.Contains(t, page, `href="/demo/customers"`)
	assert.Contains(t, page, `action="/demo/login"`)
	assert.Contains(t, page, `src="//cdn.test/x.png"`, "links to another host stay as they are")
	assert.Contains(t, page, `/demo/__bunji/widget.js`)
	assert.Contains(t, page, `"/demo/__bunji/api/ask"`)

	resp, err = c.Get(proxy.URL + "/demo/customers")
	require.NoError(t, err)
	_ = resp.Body.Close()
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Equal(t, "/demo/", resp.Cookies()[0].Path)

	resp, err = c.Get(proxy.URL + "/demo/login")
	require.NoError(t, err)
	_ = resp.Body.Close()
	assert.Equal(t, "/demo/", resp.Header.Get("Location"))
}

func fetch(t *testing.T, c *http.Client, u string) string {
	t.Helper()
	resp, err := c.Get(u)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	require.Equal(t, http.StatusOK, resp.StatusCode)
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	return string(body)
}
