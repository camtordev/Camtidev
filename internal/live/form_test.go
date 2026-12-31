package live

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
)

// The button that sends a form is the one of the form or, when a script sends it, its last button that does not leave.
func TestButtonThatSendsAForm(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprint(w, `<h1>Form</h1><form><input name=title><button type=button>Cancel</button>`+
			`<button type=button>Send</button></form><form><input name=name><button type=button>Add row</button>`+
			`<button>Save</button></form>`)
	}))
	defer srv.Close()
	res, err := Explore(t.Context(), Options{URL: srv.URL})
	if errors.Is(err, ErrNoBrowser) {
		t.Skip(err)
	}
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range res.Pages["/"].Elements {
		want := map[string][]string{"Send": {"title"}, "Save": {"name"}}[e.Name]
		if !slices.Equal(e.Fills, want) {
			t.Errorf("%s sends %v, want %v", e.Name, e.Fills, want)
		}
	}
}
