//go:build integration

package chrome_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/explore/chrome"
	"github.com/camtordev/bunji/internal/model"
)

// panelBody is a page shaped like the /panel of F-DEMO: a modal opened by a button and two tabs.
const panelBody = `<nav><a href="/panel">Panel</a> <a href="/clientes/1">Uno</a> <a href="/clientes/2">Dos</a> ` +
	`<a href="/clientes/3">Tres</a> <a href="/a">A</a></nav><h1>Panel</h1>` +
	`<button type="button" data-open="help">Ayuda</button>` +
	`<dialog id="help"><h2>Ayuda</h2><p>Texto de ayuda.</p>` +
	`<button type="button" onclick="this.closest('dialog').close()">Cerrar</button></dialog>` +
	`<div role="tablist"><button role="tab" id="t1" aria-selected="true" aria-controls="p1">Resumen</button>` +
	`<button role="tab" id="t2" aria-selected="false" aria-controls="p2">Actividad</button></div>` +
	`<div role="tabpanel" id="p1"><p>Resumen del día.</p></div>` +
	`<div role="tabpanel" id="p2" hidden><ul><li>Alta de cliente</li><li>Edición</li></ul></div>` +
	`<script>
document.querySelector('[data-open]').onclick = () => document.getElementById('help').showModal();
for (const tab of document.querySelectorAll('[role=tab]')) {
  tab.onclick = () => {
    for (const t of document.querySelectorAll('[role=tab]')) {
      t.setAttribute('aria-selected', t === tab ? 'true' : 'false');
      document.getElementById(t.getAttribute('aria-controls')).hidden = t !== tab;
    }
  };
}
</script>`

// statesSite serves a login, the panel, three customer details and two pages that link each other.
func statesSite(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	write := func(w http.ResponseWriter, title, body string) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprintf(w, pageTmpl, title, body)
	}
	logged := func(r *http.Request) bool {
		c, err := r.Cookie("s")
		return err == nil && c.Value == "ok"
	}
	guard := func(title, body string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if !logged(r) {
				http.Redirect(w, r, "/login", http.StatusFound)
				return
			}
			write(w, title, body)
		}
	}
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/panel", http.StatusFound)
	})
	mux.HandleFunc("GET /login", func(w http.ResponseWriter, _ *http.Request) {
		write(w, "Entrar", `<h1>Entrar</h1><form method="post" action="/login"><label for="u">Usuario</label>`+
			`<input id="u" name="user" type="email" required><label for="p">Clave</label>`+
			`<input id="p" name="pass" type="password" required><button type="submit">Entrar</button></form>`)
	})
	mux.HandleFunc("POST /login", func(w http.ResponseWriter, r *http.Request) {
		if r.FormValue("user") == "ana@x.test" && r.FormValue("pass") == "secreta" {
			http.SetCookie(w, &http.Cookie{Name: "s", Value: "ok", Path: "/"})
		}
		http.Redirect(w, r, "/panel", http.StatusFound)
	})
	mux.HandleFunc("GET /panel", guard("Panel", panelBody))
	mux.HandleFunc("GET /clientes/{id}", func(w http.ResponseWriter, r *http.Request) {
		guard("Cliente", `<nav><a href="/panel">Panel</a></nav><h1>Cliente `+r.PathValue("id")+`</h1>`+
			`<dl><dt>Correo</dt><dd>c`+r.PathValue("id")+`@x.test</dd></dl>`)(w, r)
	})
	mux.HandleFunc("GET /a", guard("A", `<h1>A</h1><a href="/b">Ir a B</a>`))
	mux.HandleFunc("GET /b", guard("B", `<h1>B</h1><a href="/a">Ir a A</a>`))
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func crawl(t *testing.T, srv *httptest.Server, limits explore.Limits) *explore.Result {
	t.Helper()
	l := launch(t, srv, chrome.Options{})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	res, err := explore.New(explore.Deps{Browser: l}).Explore(ctx, explore.Input{BaseURL: l.BaseURL(),
		LoginPath: "/login", Limits: limits,
		Roles: []explore.Role{{Name: "admin", Login: "ana@x.test", Password: "secreta"}}})
	require.NoError(t, err)
	return res
}

func screenStates(res *explore.Result, route string, kind model.StateKind) int {
	n := 0
	for _, s := range res.Model.Entities.States {
		if s.Screen == model.ScreenID(route, "GET") && (kind == "" || s.Kind == kind) {
			n++
		}
	}
	return n
}

// TestCrawlStatesInBrowser (HU-EXP-02 in a real browser): the modal and the two tabs of the panel
// are 3 states besides the page (T-EXP-02.1), the three customer details are one state
// (T-EXP-02.2) and every state but the login has an incoming transition (T-EXP-02.4). The two
// pages that link each other end the run (T-EXP-08.2).
func TestCrawlStatesInBrowser(t *testing.T) {
	res := crawl(t, statesSite(t), explore.Limits{})
	assert.Empty(t, res.Report.Stopped, "no limit is reached")
	assert.Equal(t, 1, screenStates(res, "/panel", model.StatePage))
	assert.Equal(t, 1, screenStates(res, "/panel", model.StateModal))
	assert.Equal(t, 2, screenStates(res, "/panel", model.StateTab))
	assert.Equal(t, 1, screenStates(res, "/clientes/{id}", ""))
	assert.Equal(t, 1, screenStates(res, "/a", ""))
	assert.Equal(t, 1, screenStates(res, "/b", ""))
	incoming := map[string]bool{}
	for _, tr := range res.Model.Entities.Transitions {
		incoming[tr.To] = true
	}
	for _, s := range res.Model.Entities.States {
		if s.Screen != model.ScreenID("/login", "GET") {
			assert.True(t, incoming[s.ID], "state %s (%s) has no incoming transition", s.ID, s.Kind)
		}
	}
}

// TestCrawlMaxStatesInBrowser (HU-EXP-08 in a real browser): a maximum of 5 states stops the run at
// 5 with the pending list.
func TestCrawlMaxStatesInBrowser(t *testing.T) {
	res := crawl(t, statesSite(t), explore.Limits{MaxStates: 5})
	assert.Equal(t, explore.StopMaxStates, res.Report.Stopped)
	assert.Len(t, res.Model.Entities.States, 5)
	list := res.Report.PendingList()
	assert.NotEmpty(t, append(list.Visits, make([]explore.PendingVisit, len(list.Clicks))...))
}
