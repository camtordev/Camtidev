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

// CA-EXP-02 in a real browser: the pickers of the browser and the controls that a visible form keeps out of sight are
// fields; a hidden token and the controls of a closed dialog are not.
func TestFieldsOfPickersAndHiddenControls(t *testing.T) {
	const body = `<form method="post"><label for="d">Since</label><input id="d" type="date" name="since">` +
		`<input type="time" name="at"><input type="datetime-local" name="when"><input type="color" name="tint">` +
		`<textarea name="body" style="display:none" required></textarea><div>editor</div>` +
		`<input type="file" name="photo" style="display:none"><input type="hidden" name="csrf" value="x">` +
		`<input name="title"><select name="country"><option value="">Choose</option>` +
		`<option value="ca">Canada</option>` +
		`<option value="us">United  States</option></select><button>Save</button></form>` +
		`<div style="display:none"><form method="post"><input name="closed"></form></div>`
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

	hidden := map[string]bool{}
	for _, e := range page.Elements {
		if e.Field == "country" {
			assert.Equal(t, []string{"Canada", "United States"}, e.Options)
		}
		if e.Field != "" {
			hidden[e.Field] = e.Hidden
		}
	}
	assert.Equal(t, map[string]bool{"since": false, "at": false, "when": false, "tint": false, "title": false,
		"country": false, "body": true, "photo": true}, hidden)
}

// CA-EXP-02 in a real browser: the viewer that Chrome puts around a JSON answer has controls of its own; they are not
// fields of the system, and the text of the answer stays.
func TestJSONAnswerHasNoControls(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"tags":["a"]}`)
	}))
	t.Cleanup(srv.Close)
	l := launch(t, srv, chrome.Options{})
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	tab, err := l.Open(ctx)
	require.NoError(t, err)

	page, err := tab.Visit(ctx, l.BaseURL()+"/api/tags")

	require.NoError(t, err)
	assert.Empty(t, page.Elements)
	assert.False(t, page.Blank)
}

// CA-ANA-04.1 in a real browser: each field says where its form sends it, with the method of the hidden _method field;
// a form without a method says nothing.
func TestFieldsSayWhereTheyGo(t *testing.T) {
	const body = `<form method="post" action="/links"><input name="url"></form>` +
		`<form method="post" action="/users/7"><input type="hidden" name="_method" value="put">` +
		`<input name="mail"></form>` +
		`<form><input name="q"></form><input name="loose">`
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
			got[e.Field] = strings.Replace(e.Sends, l.BaseURL(), "", 1)
		}
	}
	assert.Equal(t, map[string]string{"url": "POST /links", "mail": "PUT /users/7", "q": "", "loose": ""}, got)
}

// HU-EXP-03 in a real browser: a field without a name is called as the property that its framework binds to it, and
// says which component of Livewire has it.
func TestFieldsOfComponents(t *testing.T) {
	const body = `<div wire:snapshot="{&quot;memo&quot;:{&quot;name&quot;:&quot;products.product-form&quot;}}">` +
		`<label>Cost <input wire:model.live="form.purchase_price"></label><input name="sku" wire:model="other"></div>` +
		`<div wire:initial-data='{"fingerprint":{"name":"old-one"}}'><select wire:model.defer="unit"></select></div>` +
		`<div wire:snapshot="broken"><input x-model="a + b" aria-label="Total sum"></div>`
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
			got[e.Field] = e.Component
		}
	}
	assert.Equal(t, map[string]string{"purchase_price": "products.product-form", "sku": "products.product-form",
		"unit": "old-one", "total_sum": ""}, got)
}
