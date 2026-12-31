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

// A screen remembers its headings and columns, only the ones that the code has, and the buttons that are only an icon.
func TestWhatAScreenShows(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprint(w, `<h1>Grades</h1><h3>Ana Rojas</h3><table><tr><th>Final grade</th></tr><tr><td><h4>10</h4>`+
			`<a href=/drop data-original-title=Delete><i>.</i></a></td></tr></table>`)
	}))
	defer srv.Close()
	fixed := func(s string) bool { return s != "Ana Rojas" }
	res, err := Explore(t.Context(), Options{URL: srv.URL, Fixed: fixed})
	if errors.Is(err, ErrNoBrowser) {
		t.Skip(err)
	}
	if err != nil {
		t.Fatal(err)
	}
	if got := res.Pages["/"].Shows; !slices.Equal(got, []string{"Grades", "Final grade"}) {
		t.Errorf("shows = %v", got)
	}
}

// Nothing of a person stays in the names of the map, also in a screen without a record in its address.
func TestNamesOfAPersonStayOut(t *testing.T) {
	own := map[string]bool{"Shop": true, "Profile - Shop": true, "Step 2": true, "Clients": true}
	v := &visitor{opt: Options{Fixed: func(s string) bool { return own[s] }}}
	for title, want := range map[string]string{"Ana Rojas - Shop": "Shop", "Profile - Shop": "Profile - Shop",
		"Ana Rojas": "", "Clients | Shop": "Clients - Shop"} {
		if got := v.ownTitle(title); got != want {
			t.Errorf("%q gives %q, want %q", title, got, want)
		}
	}
	if !v.changes("Choose date, Nov 6, 2023") || v.changes("Step 2") || v.changes("Save") {
		t.Error("only a name with a number that the code does not have changes")
	}
	if (&visitor{}).ownTitle("Ana") != "Ana" {
		t.Error("without the code nobody can compare")
	}
}
