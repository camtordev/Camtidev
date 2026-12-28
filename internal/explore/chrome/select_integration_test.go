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

// CA-EXP-01.1: a form with lists is sent like any other: the option with that value or text, or the first one that says
// something. Before, the first list of a sign-up stopped it with an error (Family-Vault).
func TestEXP01_1_FormWithLists(t *testing.T) {
	var got string
	mux := http.NewServeMux()
	mux.HandleFunc("GET /", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprint(w, `<!doctype html><html><head><title>New</title></head><body>`+
			`<form method="post" action="/new">`+
			`<select id="sex" name="sex" required><option value="">Choose</option>`+
			`<option value="f">Female</option></select>`+
			`<select id="plan" name="plan"><option value="1">Free</option><option value="2">Paid</option></select>`+
			`<button id="go" type="submit">Send</button></form></body></html>`)
	})
	mux.HandleFunc("POST /new", func(_ http.ResponseWriter, r *http.Request) {
		got = r.FormValue("sex") + " " + r.FormValue("plan")
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	tab := tabOf(t, launch(t, srv, chrome.Options{}))
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	_, err := tab.Visit(ctx, srv.URL+"/")
	require.NoError(t, err)

	_, err = tab.Submit(ctx, []explore.Fill{{Selector: "#sex"}, {Selector: "#plan", Value: "Paid"}}, "#go")

	require.NoError(t, err)
	assert.Equal(t, "f 2", got)
}
