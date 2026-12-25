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

// CA-EXP-03.2: the answer that refuses a form sent by a script is read from the browser.
func TestEXP03_2_AnswerThatRefuses(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnprocessableEntity)
			_, _ = fmt.Fprint(w, `{"errors":{"cat_id":["The category field is required."]}}`)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprint(w, `<!doctype html><html lang="en"><body><form><input name="title"><button>Save</button>`+
			`</form><script>document.forms[0].onsubmit = (e) => { e.preventDefault(); `+
			`fetch('/api', {method: 'POST'}); }</script></body></html>`)
	}))
	t.Cleanup(srv.Close)
	l := launch(t, srv, chrome.Options{})
	tab := tabOf(t, l)
	_, err := tab.Visit(context.Background(), l.BaseURL()+"/")
	require.NoError(t, err)

	after, err := tab.Probe(context.Background(), nil, "button")

	require.NoError(t, err)
	assert.Equal(t, 422, after.Status)
	var found []explore.Sent
	for _, q := range after.Requests {
		if q.Refused != nil {
			found = append(found, q.Refused.Sent...)
		}
	}
	assert.Equal(t, []explore.Sent{{Name: "cat_id", Value: "The category field is required."}}, found)
}
