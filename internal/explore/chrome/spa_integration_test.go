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
)

// spaSite has a form that a script sends with fetch, as Inertia and single-page apps do: the server answers 422
// with the errors, which the page shows in a div.form-error next to each field and an error class on the input;
// a valid name answers 200. No document loads after the first.
func spaSite(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /orgs/create", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprint(w, `<!doctype html><html lang="en"><head><title>Create</title></head><body>`+
			`<form id="f"><div><label for="n">Name:</label><input id="n" type="text"><span id="slot"></span></div>`+
			`<button id="go" type="submit">Create</button></form><script>
document.getElementById('f').addEventListener('submit', async (ev) => {
  ev.preventDefault();
  const n = document.getElementById('n');
  const res = await fetch('/orgs', {method: 'POST', body: n.value});
  const slot = document.getElementById('slot');
  if (res.status === 422) {
    n.className = 'form-input error';
    slot.innerHTML = '<div class="form-error">' + (await res.text()) + '</div>';
  } else { n.className = 'form-input'; slot.innerHTML = ''; }
});</script></body></html>`)
	})
	mux.HandleFunc("POST /orgs", func(w http.ResponseWriter, r *http.Request) {
		buf := make([]byte, 512)
		n, _ := r.Body.Read(buf)
		switch {
		case n == 0:
			w.WriteHeader(http.StatusUnprocessableEntity)
			_, _ = fmt.Fprint(w, "The name field is required.")
		case n > 100:
			w.WriteHeader(http.StatusUnprocessableEntity)
			_, _ = fmt.Fprint(w, "The name field must not be greater than 100 characters.")
		default:
			_, _ = fmt.Fprint(w, "ok")
		}
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func nameOf(p explore.Page) explore.Element {
	for _, e := range p.Elements {
		if e.Tag == "input" {
			return e
		}
	}
	return explore.Element{}
}

// CA-EXP-03.2: the message a single-page app shows next to a field after a submission sent by a script is
// associated with that field, and the submission takes the status of the server answer. Before, the probes of
// pingcrm had status 0 and no message: no rule was found and no valid submission was ever accepted.
func TestEXP03_2_ScriptSubmissionsShowTheirStatusAndMessages(t *testing.T) {
	srv := spaSite(t)
	tab := tabOf(t, launch(t, srv, chrome.Options{}))
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	probe := func(value string) explore.Page {
		t.Helper()
		_, err := tab.Visit(ctx, srv.URL+"/orgs/create")
		require.NoError(t, err)
		p, err := tab.Probe(ctx, []explore.Fill{{Selector: "#n", Value: value}}, "#go")
		require.NoError(t, err)
		return p
	}

	empty := probe("")
	assert.Equal(t, http.StatusUnprocessableEntity, empty.Status)
	assert.Equal(t, "The name field is required.", nameOf(empty).Message)

	over := probe(fmt.Sprintf("%0256d", 0))
	assert.Equal(t, "The name field must not be greater than 100 characters.", nameOf(over).Message)

	valid := probe("Acme")
	assert.Equal(t, http.StatusOK, valid.Status)
	assert.Empty(t, nameOf(valid).Message)
}
