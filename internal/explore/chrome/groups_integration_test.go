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

// groupsBody has the ways an application writes a group of choices: labels around, labels by id, aria-label and plain
// text after the control; two forms that use the same name; a lone checkbox with its hidden twin, as Rails writes it;
// and a list too long to be anything but data.
func groupsBody() string {
	var long strings.Builder
	for i := range 31 {
		_, _ = fmt.Fprintf(&long, `<label><input type="checkbox" name="ids[]" value="%d"> Row %d</label>`, i, i)
	}
	return `<form id="a"><label><input type="radio" name="pay" value="c"> Cash </label>` +
		`<input type="radio" name="pay" value="k" id="k"><label for="k">Credit,  30 days</label>` +
		`<input type="radio" name="pay" value="g" aria-label="Gift card">` +
		`<input type="radio" name="pay" value="x" disabled> Old <br>` +
		`<input type="checkbox" name="tags[]" value="1"> New <br><input type="checkbox" name="tags[]" value="2"> Sale` +
		`<br><input type="hidden" name="active" value="0"><label><input type="checkbox" name="active" value="1"> ` +
		`Active</label>` + long.String() + `</form>` +
		`<form id="b"><label><input type="radio" name="pay" value="z"> Other form</label></form>`
}

// CA-EXP-02 in a real browser: the radio buttons, and the checkboxes, that share a name in a form carry the visible
// label of each, in page order; a lone checkbox, a control of another form and a long list carry none.
func TestEXP02_GroupsCarryTheirLabels(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprintf(w, pageTmpl, "Groups", groupsBody())
	}))
	t.Cleanup(srv.Close)
	l := launch(t, srv, chrome.Options{})
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	page, err := tabOf(t, l).Visit(ctx, l.BaseURL()+"/")
	require.NoError(t, err)

	got := map[string][]string{}
	for _, e := range page.Elements {
		key := e.Form + " " + e.Field
		if old, ok := got[key]; ok {
			assert.Equal(t, old, e.Options, "every control of the group says the same")
		}
		got[key] = e.Options
	}
	assert.Equal(t, map[string][]string{"#a pay": {"Cash", "Credit, 30 days", "Gift card"},
		"#a tags[]": {"New", "Sale"}, "#a active": {}, "#a ids[]": {}, "#b pay": {}}, got)
}
