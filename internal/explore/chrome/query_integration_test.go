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

	"github.com/camtordev/bunji/internal/explore/chrome"
)

// HU-EXP-03 in a real browser: the submit button of a GET form with an address of its own says that address and its
// hidden values, without the value of a token, the same on every page. A form that writes, one without an address and
// one whose address is broken say nothing, and are still elements of the page.
func TestEXP03_QueryOfAForm(t *testing.T) {
	body := `<form action="/find"><input type="hidden" name="kind" value="all"><input type="hidden" ` +
		`name="csrf_token" value="s3cr3t"><input name="action"><button>Find</button></form>` +
		`<form action="/save" method="post"><input name="a"><button>Save</button></form>` +
		`<form><input name="b"><button>Filter</button></form>` +
		`<form action="http://[bad"><input name="c"><button>Broken</button></form>`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprintf(w, pageTmpl, "Forms", body)
	}))
	t.Cleanup(srv.Close)
	l := launch(t, srv, chrome.Options{})
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	tab := tabOf(t, l)

	want := map[string]string{"Find": `["` + l.BaseURL() + `/find",[["kind","all"],["csrf_token",""]]]`, "Save": "",
		"Filter": "", "Broken": ""}
	for _, path := range []string{"/one", "/two/three"} {
		page, err := tab.Visit(ctx, l.BaseURL()+path)
		require.NoError(t, err)
		got := map[string]string{}
		for _, e := range page.Elements {
			if e.Tag == "button" {
				got[e.Name] = e.Query
			}
		}
		assert.Equal(t, want, got, path)
	}
}
