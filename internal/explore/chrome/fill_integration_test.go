//go:build integration

package chrome_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/explore/chrome"
)

// prefilledSite has the login of pingcrm in miniature: a form whose fields a script fills with a demo user, as a
// Vue app does; the server takes only the exact new credentials.
func prefilledSite(t *testing.T) (*httptest.Server, *[]string) {
	t.Helper()
	var got []string
	mux := http.NewServeMux()
	mux.HandleFunc("GET /login", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprint(w, `<!doctype html><html lang="es"><head><title>Entrar</title></head><body>`+
			`<form method="post" action="/login"><input id="u" name="user" type="email" required>`+
			`<input id="p" name="pass" type="password" required><button id="go" type="submit">Entrar</button></form>`+
			`<script>document.getElementById('u').value='johndoe@example.com';`+
			`document.getElementById('p').value='secret';</script></body></html>`)
	})
	mux.HandleFunc("POST /login", func(w http.ResponseWriter, r *http.Request) {
		got = append(got, r.FormValue("user")+" "+r.FormValue("pass"))
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprint(w, `<!doctype html><html><head><title>Panel</title></head><body><p>Hola</p></body></html>`)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv, &got
}

// CA-EXP-01.1: the credentials of the test user replace the values a page prefills. Before, the typed value was
// appended to the demo user of pingcrm, the email became invalid and the browser blocked the login silently.
func TestEXP01_1_LoginReplacesPrefilledValues(t *testing.T) {
	srv, got := prefilledSite(t)
	l := launch(t, srv, chrome.Options{})
	tab := tabOf(t, l)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	_, err := tab.Visit(ctx, srv.URL+"/login")
	require.NoError(t, err)

	fills := []explore.Fill{{Selector: "#u", Value: "ana@x.test"}, {Selector: "#p", Value: "secreta"}}
	page, err := tab.Submit(ctx, fills, "#go")

	require.NoError(t, err)
	assert.Equal(t, []string{"ana@x.test secreta"}, *got)
	assert.True(t, strings.HasSuffix(page.URL, "/login"))
	assert.Equal(t, "Panel", page.Title)
}
