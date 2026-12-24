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

// CA-EXP-05.1 in a real browser: a page whose script never ends is read after stopping it, marked as timed out, and
// the tab goes on with the next page.
func TestPageWhoseScriptNeverEnds(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		body := "<p>ok</p>"
		if r.URL.Path == "/loop" {
			body = "<p>loop</p><script>setTimeout(function(){while(true){}}, 50)</script>"
		}
		_, _ = fmt.Fprintf(w, pageTmpl, "Page", body)
	}))
	t.Cleanup(srv.Close)
	l := launch(t, srv, chrome.Options{PageTimeout: 3 * time.Second})
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	tab, err := l.Open(ctx)
	require.NoError(t, err)

	loop, err := tab.Visit(ctx, l.BaseURL()+"/loop")
	require.NoError(t, err)
	assert.True(t, loop.TimedOut)
	next, err := tab.Visit(ctx, l.BaseURL()+"/next")
	require.NoError(t, err)
	assert.False(t, next.TimedOut)
	assert.Equal(t, 200, next.Status)
}
