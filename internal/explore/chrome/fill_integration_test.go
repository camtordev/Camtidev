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

// A v-model input has no name attribute and an id generated on every render, as pingcrm's Vue inputs: its field
// is named from its label and its selector never uses the generated id, so it still finds the field next visit.
func TestEXP06_1_VueInputsGetAFieldNameAndAStableSelector(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /contacts/create", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprint(w, `<!doctype html><html lang="en"><head><title>Create</title></head><body><form>`+
			`<label for="text-input-673317db-90d5-4f0c-8f88-5a0a44348c82">First name:</label>`+
			`<input id="text-input-673317db-90d5-4f0c-8f88-5a0a44348c82" type="text">`+
			`<input id="text-input-9eb383bc242c48c9a42a" type="email" aria-label="E-mail address">`+
			`<input id="phone" type="tel" placeholder="Teléfono móvil">`+
			`<button type="submit">Create</button></form></body></html>`)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	tab := tabOf(t, launch(t, srv, chrome.Options{}))
	page, err := tab.Visit(context.Background(), srv.URL+"/contacts/create")
	require.NoError(t, err)

	byField := map[string]explore.Element{}
	for _, e := range page.Elements {
		if e.Tag == "input" {
			byField[e.Field] = e
		}
	}
	require.Contains(t, byField, "first_name")
	require.Contains(t, byField, "e_mail_address")
	require.Contains(t, byField, "telefono_movil")
	assert.NotContains(t, byField["first_name"].Selector, "673317db", "a generated id is not a selector")
	assert.NotContains(t, byField["e_mail_address"].Selector, "9eb383bc")
	assert.Equal(t, "#phone", byField["telefono_movil"].Selector, "a hand-written id still is")
}

// CA-EXP-03.1: the field of the text editor of Rails is the hidden input where it writes (FitPlan); a token is not one.
func TestEXP03_1_FieldOfTheEditorOfRails(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprint(w, `<!doctype html><html lang="en"><body><form method="post" action="/diets">`+
			`<input type="hidden" name="authenticity_token" value="x"><input name="diet[name]">`+
			`<input type="hidden" name="diet[description]" id="trix_1"><trix-editor input="trix_1" role="textbox" `+
			`contenteditable style="display:block">a</trix-editor><button>Save</button></form></body></html>`)
	}))
	t.Cleanup(srv.Close)
	l := launch(t, srv, chrome.Options{})

	p, err := tabOf(t, l).Visit(context.Background(), l.BaseURL()+"/")

	require.NoError(t, err)
	var fields []string
	for _, e := range p.Elements {
		if e.Field != "" {
			fields = append(fields, e.Tag+" "+e.Field)
		}
	}
	assert.ElementsMatch(t, []string{"input diet[name]", "textarea diet[description]"}, fields)
}

// CA-EXP-03.1: a control without a name has the one at the end of its id when that is a path, and a button that works
// as a switch is a control too, as in the panels made with Filament (invento).
func TestEXP03_1_ControlsNamedByTheirID(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprint(w, `<!doctype html><html lang="en"><body><form method="post" action="/orders">`+
			`<select id="data.supplier_id"><option value="1">A</option></select>`+
			`<input id="data.date" x-model="displayText" readonly><select id="data.order_id" hidden></select>`+
			`<label for="data.delivered">Delivered *</label><button type="button" role="switch" id="data.delivered" `+
			`aria-checked="false">x</button><button type="button" role="switch" id="dark">Dark</button>`+
			`<button>Create</button></form></body></html>`)
	}))
	t.Cleanup(srv.Close)
	l := launch(t, srv, chrome.Options{})

	p, err := tabOf(t, l).Visit(context.Background(), l.BaseURL()+"/")

	require.NoError(t, err)
	var fields []string
	for _, e := range p.Elements {
		fields = append(fields, e.Tag+" "+e.Type+" "+e.Field)
	}
	assert.Equal(t, []string{"select  supplier_id", "input text date", "input checkbox delivered", "button button ",
		"button submit ", "select  order_id"}, fields)
}

// CA-EXP-03.1: a list made by a library keeps its value in a control that is only hidden from the readers of the screen
// (PhoneCareHub, with Material UI).
func TestEXP03_1_ControlBehindAList(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprint(w, `<!doctype html><html lang="en"><body><form method="post" action="/x">`+
			`<div role="combobox" tabindex="0" aria-expanded="false">Pending</div>`+
			`<input aria-hidden="true" tabindex="-1" name="status" value="pending" `+
			`style="opacity:0;position:absolute">`+
			`<input name="note"><button>Save</button></form></body></html>`)
	}))
	t.Cleanup(srv.Close)
	l := launch(t, srv, chrome.Options{})

	p, err := tabOf(t, l).Visit(context.Background(), l.BaseURL()+"/")

	require.NoError(t, err)
	var fields []string
	for _, e := range p.Elements {
		if e.Field != "" {
			fields = append(fields, e.Field)
		}
	}
	assert.Equal(t, []string{"note", "status"}, fields)
}

// CA-EXP-03.1: a label written next to a control and joined to nothing names it, as a person reads it (rails-base-app).
// A label among several controls names none of them.
func TestEXP03_1_LabelThatNothingJoins(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprint(w, `<!doctype html><html lang="en"><body><form method="post" action="/x">`+
			`<div><label for="email">Your mail</label><input type="email"></div>`+
			`<div><label>Full name</label><span><input type="text"></span></div>`+
			`<div><label for="key">Key</label><input></div><div><label for="key">Repeat key</label><input></div>`+
			`<label for="lastName">Last name</label><input id="lastName">`+
			`<label for="input-7">Address<input id="input-7" name="mail"></label>`+
			`<div><label>Dates</label><input type="date"><input type="date"></div>`+
			`<button>Save</button></form></body></html>`)
	}))
	t.Cleanup(srv.Close)
	l := launch(t, srv, chrome.Options{})

	p, err := tabOf(t, l).Visit(context.Background(), l.BaseURL()+"/")

	require.NoError(t, err)
	labels := map[string]string{}
	for _, e := range p.Elements {
		if e.Field != "" {
			labels[e.Field] = e.Label
		}
	}
	assert.Equal(t, map[string]string{"email": "Your mail", "full_name": "Full name",
		"lastName": "Last name", "mail": "Address",
		"key": "Key", "repeat_key": "Repeat key"}, labels)
}

// CA-EXP-03.2: the body of the request tells how the application calls its fields, as JSON or as a form with parts.
func TestEXP03_2_BodyOfTheRequest(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprint(w, `<!doctype html><html lang="en"><body><form><label>First name<input></label>`+
			`<button>Save</button></form><script>document.forms[0].onsubmit = (e) => { e.preventDefault(); `+
			`const v = document.querySelector('input').value, d = new FormData(); d.append('person[firstName]', v); `+
			`fetch('/api', {method: 'POST', headers: {'Content-Type': 'application/json'}, `+
			`body: JSON.stringify({person: {firstName: v}, tags: [1]})}); `+
			`fetch('/parts', {method: 'POST', body: d}); }</script></body></html>`)
	}))
	t.Cleanup(srv.Close)
	l := launch(t, srv, chrome.Options{})
	tab := tabOf(t, l)
	p, err := tab.Visit(context.Background(), l.BaseURL()+"/")
	require.NoError(t, err)
	require.Len(t, p.Elements, 2)
	control, button := p.Elements[0], p.Elements[1]
	if control.Tag == "button" { // the browser gives them in the order of its accessibility tree
		control, button = button, control
	}
	assert.True(t, control.Guessed)

	after, err := tab.Probe(context.Background(), []explore.Fill{{Selector: control.Selector, Value: "Ana"}},
		button.Selector)

	require.NoError(t, err)
	sent := map[string][]explore.Sent{}
	for _, q := range after.Requests {
		if q.Body != nil {
			sent[strings.TrimPrefix(q.URL, l.BaseURL())] = q.Body.Sent
		}
	}
	assert.Equal(t, map[string][]explore.Sent{
		"/api":   {{Name: "firstName", Value: "Ana"}, {Name: "tags", Value: "1"}},
		"/parts": {{Name: "person[firstName]", Value: "Ana"}}}, sent)
}
