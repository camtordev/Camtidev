//go:build integration

package chrome_test

import (
	"context"
	"fmt"
	"html"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/explore/chrome"
	"github.com/camtordev/bunji/internal/model"
)

// customerForm renders the customer form with the values and the error messages of a submission.
// Each message is tied to its field by aria-describedby, as Laravel and most frameworks render it.
func customerForm(values, errs map[string]string) string {
	field := func(id, label, typ, extra string) string {
		msg := ""
		describedBy := ""
		if m := errs[id]; m != "" {
			msg = `<span class="invalid-feedback" id="e-` + id + `">` + html.EscapeString(m) + `</span>`
			describedBy = ` aria-invalid="true" aria-describedby="e-` + id + `"`
		}
		return `<div><label for="` + id + `">` + label + `</label><input id="` + id + `" name="` + id + `" type="` +
			typ + `" value="` + html.EscapeString(values[id]) + `"` + extra + describedBy + `>` + msg + `</div>`
	}
	return `<nav><a href="/clientes">Clientes</a></nav><h1>Nuevo cliente</h1>` +
		`<form id="cliente" method="post" action="/clientes/nuevo">` +
		field("nombre", "Nombre", "text", ` required maxlength="80"`) +
		field("correo", "Correo", "email", ` required`) +
		`<button type="submit">Guardar</button></form>`
}

// formSite serves a login, a list of customers that shows their emails and a customer form that
// the server validates: required name of at most 80 characters, required, valid and unique email.
func formSite(t *testing.T) *httptest.Server {
	t.Helper()
	var mu sync.Mutex
	emails := []string{"lucia@x.test"}
	mux := http.NewServeMux()
	write := func(w http.ResponseWriter, status int, title, body string) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(status)
		_, _ = fmt.Fprintf(w, pageTmpl, title, body)
	}
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/clientes", http.StatusFound)
	})
	mux.HandleFunc("GET /login", func(w http.ResponseWriter, _ *http.Request) {
		write(w, 200, "Entrar", `<form method="post" action="/login"><label for="u">Usuario</label>`+
			`<input id="u" name="user" type="email"><label for="p">Clave</label>`+
			`<input id="p" name="pass" type="password"><button type="submit">Entrar</button></form>`)
	})
	mux.HandleFunc("POST /login", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/clientes", http.StatusFound)
	})
	mux.HandleFunc("GET /clientes", func(w http.ResponseWriter, _ *http.Request) {
		mu.Lock()
		list := strings.Join(emails, "</li><li>")
		mu.Unlock()
		write(w, 200, "Clientes",
			`<h1>Clientes</h1><a href="/clientes/nuevo">Nuevo cliente</a><ul><li>`+list+`</li></ul>`)
	})
	mux.HandleFunc("GET /clientes/nuevo", func(w http.ResponseWriter, _ *http.Request) {
		write(w, 200, "Nuevo cliente", customerForm(nil, nil))
	})
	mux.HandleFunc("POST /clientes/nuevo", func(w http.ResponseWriter, r *http.Request) {
		values := map[string]string{"nombre": r.FormValue("nombre"), "correo": r.FormValue("correo")}
		mu.Lock()
		errs := validate(values, emails)
		if len(errs) == 0 {
			emails = append(emails, values["correo"])
		}
		mu.Unlock()
		if len(errs) > 0 {
			write(w, http.StatusUnprocessableEntity, "Nuevo cliente", customerForm(values, errs))
			return
		}
		http.Redirect(w, r, "/clientes", http.StatusSeeOther)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func validate(v map[string]string, emails []string) map[string]string {
	errs := map[string]string{}
	switch {
	case v["nombre"] == "":
		errs["nombre"] = "El nombre es obligatorio."
	case len(v["nombre"]) > 80:
		errs["nombre"] = "El nombre no puede superar 80 caracteres."
	}
	switch {
	case v["correo"] == "":
		errs["correo"] = "El correo es obligatorio."
	case !strings.Contains(v["correo"], "@"):
		errs["correo"] = "El correo no es válido."
	}
	for _, e := range emails {
		if v["correo"] == e {
			errs["correo"] = "El correo ya está registrado."
		}
	}
	return errs
}

// TestProbeFormInBrowser (HU-EXP-03 in a real browser): the customer form is submitted four times;
// the messages of required, email, unique and maxLength reach their field with the language of the
// page, and the valid submission is accepted.
func TestProbeFormInBrowser(t *testing.T) {
	srv := formSite(t)
	l := launch(t, srv, chrome.Options{})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	res, err := explore.New(explore.Deps{Browser: l}).Explore(ctx, explore.Input{BaseURL: l.BaseURL(),
		LoginPath: "/login", Roles: []explore.Role{{Name: "admin", Login: "ana@x.test", Password: "secreta"}}})
	require.NoError(t, err)
	var probes []explore.ProbeRecord
	for _, p := range res.Report.Probes {
		if p.Route == "/clientes/nuevo" {
			probes = append(probes, p)
		}
	}
	require.Len(t, probes, 4)
	for i, p := range probes[:3] {
		assert.False(t, p.Accepted, "probe %d (%s)", i, p.Kind)
		assert.Equal(t, 422, p.Status, "probe %d (%s)", i, p.Kind)
		assert.NotEmpty(t, p.Messages, "probe %d (%s)", i, p.Kind)
	}
	assert.True(t, probes[3].Accepted, "valid: %+v", probes[3])

	b, err := model.NewBuilder()
	require.NoError(t, err)
	m, err := b.Build(context.Background(), res.Model)
	require.NoError(t, err)
	screen := model.ScreenID("/clientes/nuevo", "GET")
	want := map[string]map[model.RuleKind]string{
		model.FieldID(screen, "correo"): {model.RuleRequired: "El correo es obligatorio.",
			model.RuleEmail: "El correo no es válido.", model.RuleUnique: "El correo ya está registrado."},
		model.FieldID(screen, "nombre"): {model.RuleRequired: "El nombre es obligatorio.",
			model.RuleMaxLength: "El nombre no puede superar 80 caracteres."},
	}
	for field, rules := range want {
		for kind, text := range rules {
			assert.Equal(t, text, messageOf(m, field, kind), "%s %s", field, kind)
		}
	}
}

func messageOf(m *model.Model, field string, kind model.RuleKind) string {
	for _, r := range m.Rules {
		if r.Field == field && r.Kind == kind {
			return r.Messages["es"]
		}
	}
	return ""
}
