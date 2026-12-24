//go:build integration

package chrome_test

import (
	"context"
	"encoding/json"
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

// tokenApp is a single-page application like F-RS: the login answers a token that only the memory of the page keeps,
// and the scripts send it in the Authorization header. The administrator's page also asks for the users.
// The refused call is not the last one, because the last answer decides whether a login sent by a script worked.
const tokenApp = `<!doctype html><html lang="es"><head><meta charset="utf-8"><title>App</title></head><body>
<div id="root"><form><label for="u">Correo</label><input id="u" name="email" type="email">
<label for="p">Clave</label><input id="p" name="password" type="password">
<button type="submit">Entrar</button></form></div>
<script>
const get = (path, token) => fetch(path, {headers: {Authorization: 'Bearer ' + token}});
get('/api/customers', null);
document.querySelector('form').addEventListener('submit', async (e) => {
  e.preventDefault();
  const res = await fetch('/api/login', {method: 'POST', body: document.querySelector('#u').value});
  const token = await res.text();
  document.querySelector('#root').innerHTML = '<h1>Clientes</h1><button type="button">Nuevo</button>';
  await get('/api/audit', token);
  await get('/api/customers', token);
  if (token.includes('admin')) await get('/api/users', token);
});
</script></body></html>`

func tokenSite(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprint(w, tokenApp)
	})
	mux.HandleFunc("POST /api/login", func(w http.ResponseWriter, r *http.Request) {
		buf := make([]byte, 5)
		_, _ = r.Body.Read(buf)
		_, _ = fmt.Fprintf(w, "s3cr3t-%s", buf)
	})
	api := func(path, role string) {
		mux.HandleFunc("GET "+path, func(w http.ResponseWriter, r *http.Request) {
			switch token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer s3cr3t-"); {
			case token == "" || token == "Bearer null":
				w.WriteHeader(http.StatusUnauthorized)
			case !strings.HasPrefix(token, role):
				w.WriteHeader(http.StatusForbidden)
			default:
				_, _ = fmt.Fprint(w, `[]`)
			}
		})
	}
	api("/api/customers", "")
	api("/api/users", "admin")
	api("/api/audit", "nobody")
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

// CA-EXP-01.2 in a real browser: with the session in a header, the access to the API is what the pages of each role
// got; a route nobody called is not denied, and the token is nowhere in the result.
func TestEXP01_2_AccessToTheAPIWithAToken(t *testing.T) {
	srv := tokenSite(t)
	l := launch(t, srv, chrome.Options{})
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	res, err := explore.New(explore.Deps{Browser: l}).Explore(ctx, explore.Input{BaseURL: l.BaseURL(),
		CheckGuests: true, Routes: []string{"/api/customers", "/api/users", "/api/audit"},
		Roles: []explore.Role{{Name: "admin", Login: "admin@x.test", Password: "p"},
			{Name: "staff", Login: "staff@x.test", Password: "p"}}})
	require.NoError(t, err)

	allowed, denied := explore.AccessAllowed, explore.AccessDenied
	access := map[string]map[string]explore.Access{}
	for _, r := range res.Report.Routes {
		if strings.HasPrefix(r.Route, "/api/") {
			access[r.Route] = r.Access
		}
	}
	assert.Equal(t, map[string]map[string]explore.Access{
		"/api/customers": {"admin": allowed, "staff": allowed},
		"/api/audit":     {"admin": denied, "staff": denied},
		"/api/users":     {"admin": allowed}}, access)
	data, err := json.Marshal(map[string]any{"report": res.Report, "model": res.Model, "network": res.Network})
	require.NoError(t, err)
	assert.NotContains(t, string(data), "s3cr3t")
}
