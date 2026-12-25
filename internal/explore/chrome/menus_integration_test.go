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

// HU-EXP-02 in a real browser: the toggle of a menu is a button although it is written as a link to "#", and each link
// of the closed menu says which one opens it; a link to a page stays a link.
func TestEXP02_TogglesOfMenus(t *testing.T) {
	body := `<nav><a id="a" href="#" class="dropdown-toggle" data-bs-toggle="dropdown">Matches</a>` +
		`<ul style="display:none" aria-labelledby="a"><li><a href="/today">Today</a></li></ul>` +
		`<div><a href="javascript:void(0)">Reports</a><ul style="display:none"><li>` +
		`<a href="/sales">Sales</a></li></ul>` +
		`</div><button data-toggle="collapse" data-target="#more">More</button>` +
		`<div id="more" style="display:none"><a href="/old">Old</a></div>` +
		`<a href="/home">Home</a><a href="#">Top</a><p>Text</p>` +
		`<div style="display:none"><a href="/lost">Lost</a></div></nav>`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprintf(w, pageTmpl, "Menus", body)
	}))
	t.Cleanup(srv.Close)
	l := launch(t, srv, chrome.Options{})
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	page, err := tabOf(t, l).Visit(ctx, l.BaseURL()+"/")

	require.NoError(t, err)
	byName := map[string]explore.Element{}
	bySelector := map[string]string{}
	for _, e := range page.Elements {
		byName[e.Name], bySelector[e.Selector] = e, e.Name
	}
	for name, popup := range map[string]string{"Matches": "menu", "Reports": "menu", "More": "true", "Home": "",
		"Top": ""} {
		assert.Equal(t, popup, byName[name].Popup, name)
	}
	assert.Empty(t, byName["Matches"].Href)
	assert.NotEmpty(t, byName["Home"].Href)
	opens := map[string]string{}
	for _, h := range page.HiddenLinks {
		opens[h.Text] = bySelector[h.Opener]
	}
	assert.Equal(t, map[string]string{"Today": "Matches", "Sales": "Reports", "Old": "More", "Lost": ""}, opens)
}
