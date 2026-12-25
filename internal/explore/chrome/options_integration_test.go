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

// HU-EXP-03 in a real browser: a list and a group of radio buttons say what each option sends, without the empty one,
// and a file input the kinds that it takes.
func TestEXP03_ValuesOfTheOptions(t *testing.T) {
	body := `<form><select name="level" aria-label="Level"><option value="">Choose</option>` +
		`<option value="low">Low</option><option value="high">High</option></select>` +
		`<label><input type="radio" name="kind" value="fire">Fire</label>` +
		`<label><input type="radio" name="kind" value="storm">Storm</label>` +
		`<input type="file" name="photo" aria-label="Photo" accept="image/*"></form>`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprintf(w, pageTmpl, "Options", body)
	}))
	t.Cleanup(srv.Close)
	l := launch(t, srv, chrome.Options{})
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	page, err := tabOf(t, l).Visit(ctx, l.BaseURL()+"/")

	require.NoError(t, err)
	values, accept := map[string][]string{}, ""
	for _, e := range page.Elements {
		if len(e.Values) > 0 {
			values[e.Field] = e.Values
		}
		accept += e.Accept
	}
	assert.Equal(t, map[string][]string{"level": {"low", "high"}, "kind": {"fire", "storm"}}, values)
	assert.Equal(t, "image/*", accept)
}
