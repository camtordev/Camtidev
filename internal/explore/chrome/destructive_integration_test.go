//go:build integration

package chrome_test

import (
	"context"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/explore/chrome"
)

// store is the data of deleteSite; its template is what a reset puts back. log records the resets
// and the changes, in order.
type store struct {
	mu        sync.Mutex
	customers map[string]string
	template  map[string]string
	log       []string
}

func (s *store) Reset(context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.customers = maps.Clone(s.template)
	s.log = append(s.log, "reset")
	return nil
}

func (s *store) remove(id, how string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.customers, id)
	s.log = append(s.log, how+" "+id)
}

func (s *store) events() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.log)
}

// deleteSite serves a list of customers whose detail page has an Eliminar form that asks with
// confirm() and an Archivar button that asks with confirm() and sends DELETE with fetch.
func deleteSite(t *testing.T, st *store) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	write := func(w http.ResponseWriter, title, body string) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprintf(w, pageTmpl, title, body)
	}
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/clientes", http.StatusFound)
	})
	mux.HandleFunc("GET /login", func(w http.ResponseWriter, _ *http.Request) {
		write(w, "Entrar", `<form method="post" action="/login"><label for="u">Usuario</label>`+
			`<input id="u" name="user" type="email"><label for="p">Clave</label>`+
			`<input id="p" name="pass" type="password"><button type="submit">Entrar</button></form>`)
	})
	mux.HandleFunc("POST /login", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/clientes", http.StatusFound)
	})
	mux.HandleFunc("GET /clientes", func(w http.ResponseWriter, _ *http.Request) {
		st.mu.Lock()
		var items []string
		for _, id := range slices.Sorted(maps.Keys(st.customers)) {
			items = append(items, `<li><a href="/clientes/`+id+`">`+st.customers[id]+`</a></li>`)
		}
		st.mu.Unlock()
		write(w, "Clientes", `<h1>Clientes</h1><ul>`+strings.Join(items, "")+`</ul>`)
	})
	mux.HandleFunc("GET /clientes/{id}", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		st.mu.Lock()
		name, ok := st.customers[id]
		st.mu.Unlock()
		if !ok {
			http.NotFound(w, r)
			return
		}
		write(w, "Cliente", `<a href="/clientes">Clientes</a><h1>`+name+`</h1>`+
			`<form id="del" method="post" action="/clientes/`+id+`/eliminar" `+
			`onsubmit="return confirm('¿Eliminar?')"><button type="submit">Eliminar</button></form>`+
			`<button type="button" id="arch" onclick="if (confirm('¿Archivar?')) fetch('/clientes/`+id+
			`', {method: 'DELETE'}).then(() => { location.href = '/clientes' })">Archivar</button>`)
	})
	mux.HandleFunc("POST /clientes/{id}/eliminar", func(w http.ResponseWriter, r *http.Request) {
		st.remove(r.PathValue("id"), "delete")
		http.Redirect(w, r, "/clientes", http.StatusSeeOther)
	})
	mux.HandleFunc("DELETE /clientes/{id}", func(w http.ResponseWriter, r *http.Request) {
		st.remove(r.PathValue("id"), "archive")
		w.WriteHeader(http.StatusNoContent)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

// TestDestructiveInBrowser (HU-EXP-04 in a real browser): the Eliminar form is destructive by its
// name and Archivar by its confirm() dialog; each runs once, accepting its dialog, between two
// resets, and the data ends as the template.
func TestDestructiveInBrowser(t *testing.T) {
	tmpl := map[string]string{"1": "Lucía García", "2": "Mateo López"}
	st := &store{customers: maps.Clone(tmpl), template: tmpl}
	srv := deleteSite(t, st)
	l := launch(t, srv, chrome.Options{})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	res, err := explore.New(explore.Deps{Browser: l, Resetter: st}).Explore(ctx, explore.Input{
		BaseURL: l.BaseURL(), LoginPath: "/login",
		Roles: []explore.Role{{Name: "admin", Login: "ana@x.test", Password: "secreta"}}})
	require.NoError(t, err)

	events := st.events()
	for _, how := range []string{"delete", "archive"} {
		i := slices.IndexFunc(events, func(e string) bool { return strings.HasPrefix(e, how+" ") })
		require.Positive(t, i, "%s ran after a reset: %v", how, events)
		require.Less(t, i, len(events)-1, events)
		assert.Equal(t, "reset", events[i-1], how)
		assert.Equal(t, "reset", events[i+1], how)
	}
	assert.Equal(t, tmpl, st.customers)

	triggers := map[string]string{}
	for _, d := range res.Report.Destructive {
		assert.True(t, d.Executed, "%+v", d)
		triggers[d.Name] = d.Trigger
	}
	assert.Equal(t, map[string]string{"Eliminar": explore.TriggerName, "Archivar": explore.TriggerDialog},
		triggers)
}
