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

// CA-EXP-03.2 in a real browser: the error of Bootstrap 3 belongs to its field, and the wrapper that Rails puts
// around a label or a control with an error is not a message.
func TestMessagesOfBootstrap3AndRails(t *testing.T) {
	const body = `<form method="post"><div class="form-group has-error"><label for="u">Username</label>` +
		`<input id="u" name="username"><p class="help-block">Username already in use.</p></div>` +
		`<div class="form-group"><input id="h" name="hint"><p class="help-block">Only letters.</p></div></form>` +
		`<form method="post"><div class="field_with_errors"><label for="n">Name</label></div>` +
		`<div class="field_with_errors"><input id="n" name="user[name]"></div>` +
		`<label for="e">Email</label><input id="e" name="user[email]"><button>Send</button></form>`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprintf(w, pageTmpl, "Form", body)
	}))
	t.Cleanup(srv.Close)
	l := launch(t, srv, chrome.Options{})
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	tab, err := l.Open(ctx)
	require.NoError(t, err)
	page, err := tab.Visit(ctx, l.BaseURL()+"/")
	require.NoError(t, err)

	got := map[string]string{}
	for _, e := range page.Elements {
		if e.Field != "" {
			got[e.Field] = e.Message
		}
	}
	assert.Equal(t, map[string]string{"username": "Username already in use.", "hint": "", "user[name]": "",
		"user[email]": ""}, got)
}
