package replica_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/replica"
)

// formApp is an application with a login form protected by a CSRF token.
func formApp(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/":
			http.Redirect(w, r, "/login", http.StatusFound)
		case r.URL.Path == "/login" && r.Method == http.MethodGet:
			http.SetCookie(w, &http.Cookie{Name: "csrf", Value: "c1", Path: "/"})
			_, _ = fmt.Fprint(w, `<html><form method="post" action="/login">
<input type="hidden" name="_token" value="c1"><input type="email" name="email">
<input type="password" name="password"><input type="checkbox" name="remember">
<button type="submit">Entrar</button></form></html>`)
		case r.URL.Path == "/login":
			c, _ := r.Cookie("csrf")
			ok := c != nil && r.FormValue("_token") == "c1" && r.FormValue("email") == "ana@demo.test" &&
				r.FormValue("password") == "secreta" && !r.Form.Has("remember")
			if !ok {
				w.WriteHeader(http.StatusUnprocessableEntity)
				return
			}
			http.SetCookie(w, &http.Cookie{Name: "app_session", Value: "s-ana", Path: "/"})
			http.Redirect(w, r, "/panel", http.StatusFound)
		default:
			_, _ = fmt.Fprint(w, `<html><h1>Panel</h1></html>`)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

// TestREP04_FormLoginWithCSRF covers the login of a test user behind a CSRF token (ADR-012).
func TestREP04_FormLoginWithCSRF(t *testing.T) {
	app := formApp(t)
	cookies, err := replica.FormLogin{}.Login(context.Background(), app.URL,
		replica.RoleLogin{Name: "admin", Login: "ana@demo.test", Password: "secreta"})
	require.NoError(t, err)
	names := map[string]string{}
	for _, c := range cookies {
		names[c.Name] = c.Value
		assert.Equal(t, "/", c.Path)
	}
	assert.Equal(t, "s-ana", names["app_session"])
}

// TestREP04_FormLoginRejected reports a login the application does not accept.
func TestREP04_FormLoginRejected(t *testing.T) {
	app := formApp(t)
	_, err := replica.FormLogin{}.Login(context.Background(), app.URL,
		replica.RoleLogin{Name: "admin", Login: "ana@demo.test", Password: "mala"})
	require.ErrorIs(t, err, replica.ErrLogin)
}
