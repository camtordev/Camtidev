//go:build integration

package chrome_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/explore/chrome"
)

// A menu that stays over the button, as when its styles come from the Internet, does not take the click.
func TestCoveredButtonSendsItsForm(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			_, _ = fmt.Fprintf(w, "<h1>Saved %s</h1>", r.FormValue("name"))
			return
		}
		_, _ = fmt.Fprint(w, `<h1>New</h1><form method="post"><input name="name"><button id="b">Save</button></form>`+
			`<a href="/logout" style="position:fixed;inset:0;z-index:9">Log out</a>`)
	}))
	defer srv.Close()
	l := launch(t, srv, chrome.Options{})
	tab, err := l.Open(t.Context())
	require.NoError(t, err)
	_, err = tab.Visit(t.Context(), l.BaseURL()+"/new")
	require.NoError(t, err)
	page, err := tab.Probe(t.Context(), []explore.Fill{{Selector: `input[name="name"]`, Value: "Ana"}}, "#b")
	require.NoError(t, err)
	assert.Contains(t, page.Text, "Saved Ana")
}
