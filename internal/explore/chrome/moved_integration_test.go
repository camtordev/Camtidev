//go:build integration

package chrome_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/explore/chrome"
)

// CA-EXP-01.1: a page that goes on to another one while it is read gives the page where it ends (mini-digi).
func TestEXP01_1_PageThatGoesOnWhileItIsRead(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if r.URL.Path == "/end" {
			_, _ = fmt.Fprint(w, `<!doctype html><title>End</title><button>Ready</button>`)
			return
		}
		_, _ = fmt.Fprint(w, `<!doctype html><title>Start</title>`+strings.Repeat(`<button>Wait</button>`, 1500)+
			`<script>setTimeout(() => { location = '/end' }, `+strings.TrimPrefix(r.URL.Path, "/")+`)</script>`)
	}))
	t.Cleanup(srv.Close)
	l := launch(t, srv, chrome.Options{})
	tab := tabOf(t, l)
	for _, after := range []string{"450", "600", "900"} {
		p, err := tab.Visit(context.Background(), l.BaseURL()+"/"+after)
		require.NoError(t, err)
		assert.Contains(t, []string{"Start", "End"}, p.Title)
		require.NotEmpty(t, p.Elements)
	}
}
