//go:build integration

package chrome_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/explore/chrome"
)

// controlled is a form of React in miniature: each field ignores a value written on the element itself, and the state
// that one change leaves is only seen by the next script.
const controlled = `<script>
let state = {}, next = {};
for (const el of document.querySelectorAll('[data-state]')) {
  const own = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value');
  let known = el.value;
  Object.defineProperty(el, 'value', {get() { return own.get.call(this); },
    set(v) { known = v; own.set.call(this, v); }});
  el.addEventListener('input', () => {
    if (own.get.call(el) === known) return;
    known = own.get.call(el);
    next = {...state, [el.id]: known};
    queueMicrotask(() => { state = next; document.querySelector('[name=state]').value = JSON.stringify(state); });
  });
}
</script>`

func choicesSite(t *testing.T) (*httptest.Server, *map[string]string) {
	t.Helper()
	got := map[string]string{}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /new", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprint(w, `<!doctype html><html lang="es"><body>
<form method="post" action="/new" enctype="multipart/form-data">
<select id="kind" name="kind"><option value="">Elige</option>
<option value="a">A</option><option value="b">B</option></select>
<label><input id="m" type="radio" name="sex" value="m">M</label>
<label><input type="radio" name="sex" value="f">F</label>
<label><input id="terms" type="checkbox" name="terms" value="yes" required>Acepto</label>
<input id="photo" type="file" name="photo" accept="image/*" required>
<input id="first" data-state><input id="last" data-state><input type="hidden" name="state">
<button id="go">Guardar</button></form>`+controlled+`</body></html>`)
	})
	mux.HandleFunc("POST /new", func(w http.ResponseWriter, r *http.Request) {
		for _, name := range []string{"kind", "sex", "terms", "state"} {
			got[name] = r.FormValue(name)
		}
		if _, head, err := r.FormFile("photo"); err == nil {
			got["photo"] = head.Filename + " " + head.Header.Get("Content-Type")
		}
		_, _ = fmt.Fprint(w, `<!doctype html><html><body><p>Listo</p></body></html>`)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv, &got
}

// CA-EXP-03.1: a valid submission makes the choices that the form needs. A text that is no option left the lists empty,
// and nobody marked the radio buttons, so the application refused the valid values of every other field.
func TestEXP03_1_ValidSubmissionMakesTheChoices(t *testing.T) {
	srv, got := choicesSite(t)
	tab := tabOf(t, launch(t, srv, chrome.Options{}))
	_, err := tab.Visit(context.Background(), srv.URL+"/new")
	require.NoError(t, err)

	_, err = tab.Probe(context.Background(), []explore.Fill{
		{Selector: "#kind", Value: "Valor de prueba", Choose: true}, {Selector: "#m", Choose: true},
		{Selector: "#terms", Choose: true}, {Selector: "#photo", Choose: true},
		{Selector: "#first", Value: "Ana"}, {Selector: "#last", Value: "Paz"}}, "#go")

	require.NoError(t, err)
	assert.Equal(t, map[string]string{"kind": "a", "sex": "m", "terms": "yes", "photo": "prueba.png image/png",
		"state": `{"first":"Ana","last":"Paz"}`}, *got)
}

// CA-EXP-01.1: a login that asks for the kind of the user, in a list or with radio buttons, gets the one of the role.
func TestEXP01_1_LoginWithAKindOfUser(t *testing.T) {
	var sent []string
	mux := http.NewServeMux()
	mux.HandleFunc("GET /login", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprint(w, `<!doctype html><html lang="en"><body><form method="post" action="/login">`+
			`<select name="kind"><option selected>-- SELECT --</option><option>Customer</option>`+
			`<option value="s">Staff</option></select><label><input type="radio" name="as" value="1">One</label>`+
			`<label><input type="radio" name="as" value="2" id="two">Two</label>`+
			`<input name="email"><input type="password" name="pw"><button>Login</button></form></body></html>`)
	})
	mux.HandleFunc("POST /login", func(w http.ResponseWriter, r *http.Request) {
		sent = append(sent, r.PostFormValue("kind")+" "+r.PostFormValue("as"))
		_, _ = fmt.Fprint(w, "<p>in</p>")
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	l := launch(t, srv, chrome.Options{})
	tab := tabOf(t, l)
	_, err := tab.Visit(context.Background(), l.BaseURL()+"/login")
	require.NoError(t, err)

	_, err = tab.Submit(context.Background(), []explore.Fill{{Selector: "select", Value: "Staff"},
		{Selector: "#two", Choose: true}, {Selector: "input[name=email]", Value: "ana"},
		{Selector: "input[name=pw]", Value: "x"}}, "button")

	require.NoError(t, err)
	assert.Equal(t, []string{"s 2"}, sent)
}
