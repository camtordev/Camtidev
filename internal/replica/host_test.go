package replica_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/replica"
)

// strictApp refuses every host but the ones of a local machine, as Django and Rails do, and writes whole addresses.
func strictApp() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		own := "http://" + r.Host
		switch {
		case !strings.HasPrefix(r.Host, "127.0.0.1:"):
			http.Error(w, "DisallowedHost "+r.Host, http.StatusBadRequest)
		case r.Method == http.MethodPost && r.Header.Get("Origin") != own:
			http.Error(w, "forged request from "+r.Header.Get("Origin"), http.StatusForbidden)
		case r.URL.Path == "/data":
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprintf(w, `{"next":"%s"}`, strings.ReplaceAll(own+"/p/2", "/", `\/`))
		default:
			w.Header().Set("Content-Type", "text/html")
			_, _ = fmt.Fprintf(w, `<html><head></head><body><a href="%s/customers/5">Last</a></body></html>`, own)
		}
	})
}

// CA-REP-08.1: the application sees the local host with which it was explored, and the addresses that it writes reach
// the browser with the public one: a link of F-LAR led to the name of its container.
func TestREP08_1_AddressesOfTheApplication(t *testing.T) {
	const public = "https://demo.example.test"
	e := newEnv(t, envOptions{upstream: strictApp(), cfg: replica.Config{PublicURL: public}})
	c := e.session()

	resp, err := c.Get(e.server.URL + "/")
	require.NoError(t, err)
	page := body(t, resp)
	assert.Equal(t, http.StatusOK, resp.StatusCode, page)
	assert.Contains(t, page, `<a href="`+public+`/customers/5">Last</a>`)

	resp, err = c.Get(e.server.URL + "/data")
	require.NoError(t, err)
	assert.Equal(t, `{"next":"https:\/\/demo.example.test\/p\/2"}`, body(t, resp))

	req, err := http.NewRequest(http.MethodPost, e.server.URL+"/", nil)
	require.NoError(t, err)
	req.Header.Set("Origin", e.server.URL)
	resp, err = c.Do(req)
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode, body(t, resp))

	req, err = http.NewRequest(http.MethodPost, e.server.URL+"/", nil)
	require.NoError(t, err)
	req.Header.Set("Origin", "http://evil.example")
	resp, err = c.Do(req)
	require.NoError(t, err)
	assert.Equal(t, http.StatusForbidden, resp.StatusCode, "a forged request stays forged")
	_ = resp.Body.Close()
}

// ADR-012: the login of a session talks to the application with the host that it knows, and follows its redirects,
// also with the whole address.
func TestREP04_FormLoginWithTheLocalHost(t *testing.T) {
	inner := formApp(t).Config.Handler
	app := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.Host, "127.0.0.1:") {
			http.Error(w, "DisallowedHost", http.StatusBadRequest)
			return
		}
		if r.URL.Path == "/" {
			http.Redirect(w, r, "http://"+r.Host+"/login", http.StatusFound)
			return
		}
		inner.ServeHTTP(w, r)
	}))
	t.Cleanup(app.Close)

	upstream := strings.Replace(app.URL, "127.0.0.1", "localhost", 1)
	cookies, err := replica.FormLogin{}.Login(context.Background(), upstream,
		replica.RoleLogin{Name: "admin", Login: "ana@demo.test", Password: "secreta"})

	require.NoError(t, err)
	assert.Len(t, cookies, 2)
}
