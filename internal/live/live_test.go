package live

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// shop is a small system that counts the writes that arrive to it.
type shop struct {
	mu     sync.Mutex
	writes []string
}

func (s *shop) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.URL.Path != "/login" || strings.Contains(r.URL.Path, "hapus") {
		s.mu.Lock()
		s.writes = append(s.writes, r.Method+" "+r.URL.Path)
		s.mu.Unlock()
	}
	c, _ := r.Cookie("who")
	switch {
	case r.URL.Path == "/login" && r.Method == http.MethodPost:
		if r.FormValue("password") != "right" {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		http.SetCookie(w, &http.Cookie{Name: "who", Value: r.FormValue("email")})
		http.Redirect(w, r, "/home", http.StatusSeeOther)
	case r.URL.Path == "/login":
		_, _ = fmt.Fprint(w,
			`<h1>Enter</h1><form method=post action=/login><input name=email type=email>`+
				`<input name=password type=password><button>Go</button></form>`)
	case c == nil:
		http.Redirect(w, r, "/login", http.StatusSeeOther)
	case r.URL.Path == "/home":
		_, _ = fmt.Fprint(w, `<h1>Home</h1><a href=/items>Items</a> <a href=/logout>Log out</a>
<button onclick="fetch('/ping',{method:'POST'})">Ping</button><button onclick="d.showModal()">Help</button>
<button onclick="fetch('/items/3/hapus')">Bersihkan</button>`+
			`<button onclick="location='/items/hapus/4'">Kosongkan</button>
<dialog id=d><h2>How it works</h2><button>Close</button></dialog>`)
	case r.URL.Path == "/items":
		_, _ = fmt.Fprint(w,
			`<h1>Items</h1><table><tbody><tr><td><a href=/items/1>Ana Rojas</a> `+
				`<a href=/items/1/hapus>Hapus</a></td></tr>`+
				`<tr><td><a href=/items/2>Luis Paz</a></td></tr></tbody></table>`)
	case strings.HasPrefix(r.URL.Path, "/items/"):
		_, _ = fmt.Fprintf(w,
			`<h1>Client %s</h1><form method=post action=%s>`+
				`<label for=n>Name</label><input id=n name=name required maxlength=40 value="Ana Rojas">`+
				`<button>Save</button></form>`,
			r.URL.Path[7:], r.URL.Path)
	case r.URL.Path == "/logout":
		http.SetCookie(w, &http.Cookie{Name: "who", MaxAge: -1})
	default:
		http.NotFound(w, r)
	}
}

func explore(t *testing.T, users ...User) (*Result, *shop) {
	t.Helper()
	s := &shop{}
	srv := httptest.NewServer(s)
	t.Cleanup(srv.Close)
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	res, err := Explore(ctx, Options{URL: srv.URL, Users: users,
		Reads: map[string]bool{"/home": true, "/items": true, "/items/{id}": true, "/items/{id}/hapus": false}})
	if errors.Is(err, ErrNoBrowser) {
		t.Skip(err)
	}
	if err != nil {
		t.Fatal(err)
	}
	return res, s
}

func TestExplore(t *testing.T) {
	res, s := explore(t, User{Role: "staff", User: "a@b.c", Password: "right"})
	if len(s.writes) != 0 {
		t.Fatalf("the system received writes: %v", s.writes)
	}
	if !slices.Contains(res.Avoided, "/items/{id}/hapus") {
		t.Errorf("the links that delete were not noted: %v", res.Avoided)
	}
	if res.Blocked == 0 {
		t.Error("the write of the button Ping was not counted")
	}
	checkScreens(t, res)
	checkWhatOpens(t, res)
}

// checkScreens checks that every screen was found and that nothing of a customer is in them.
func checkScreens(t *testing.T, res *Result) {
	t.Helper()
	for _, p := range []string{"/login", "/home", "/items", "/items/{id}"} {
		if res.Pages[p] == nil {
			t.Fatalf("%s was not found", p)
		}
	}
	if got := res.Pages["/items/{id}"].Title; got != "" {
		t.Errorf("the title %q is data of a record", got)
	}
	if all, _ := json.Marshal(res.Pages); strings.Contains(string(all), "Ana Rojas") {
		t.Error("the name of a customer is in the map")
	}
	f := res.Pages["/items/{id}"].Fields[0]
	if f.Name != "name" || f.Label != "Name" || !f.Required || f.MaxLength != 40 {
		t.Errorf("field = %+v", f)
	}
}

// checkWhatOpens checks the states, the access of each role and what the form of a record sends.
func checkWhatOpens(t *testing.T, res *Result) {
	t.Helper()
	if st := res.Pages["/home"].States; len(st) != 1 || st[0].Kind != "modal" || st[0].Title != "How it works" {
		t.Errorf("states = %+v", st)
	}
	if a := res.Access["/home"]; a[Public] == 200 || a["staff"] != 200 {
		t.Errorf("access = %v", a)
	}
	i := slices.IndexFunc(res.Pages["/items/{id}"].Elements, func(e Element) bool { return e.Name == "Save" })
	if e := res.Pages["/items/{id}"].Elements[i]; e.Submits != "POST /items/{id}" || !slices.Equal(e.Fills,
		[]string{"name"}) {
		t.Errorf("save = %+v", e)
	}
}

func TestWrongPassword(t *testing.T) {
	res, _ := explore(t, User{Role: "staff", User: "a@b.c", Password: "wrong"})
	if len(res.Notes) != 1 || !strings.Contains(res.Notes[0], "did not accept") || slices.Contains(res.Roles, "staff") {
		t.Fatalf("notes = %v, roles = %v", res.Notes, res.Roles)
	}
	if strings.Contains(res.Notes[0], "wrong") {
		t.Error("the note has the password")
	}
}

func TestAllowed(t *testing.T) {
	x := &tab{host: "localhost"}
	cases := []struct {
		method, url, kind string
		open, want        bool
	}{
		{"GET", "http://localhost:3000/a", "Document", false, true},
		{"POST", "http://localhost:3000/a", "XHR", false, false},
		{"DELETE", "http://localhost:5000/a", "Fetch", false, false},
		{"POST", "http://localhost:3000/login", "Document", true, true},
		{"POST", "https://other.com/x", "XHR", true, false},
		{"GET", "https://other.com/track", "XHR", false, false},
		{"GET", "https://cdn.com/a.css", "Stylesheet", false, true},
	}
	for _, c := range cases {
		x.open.Store(c.open)
		if got := x.allowed(c.method, c.url, c.kind); got != c.want {
			t.Errorf("%s %s = %v", c.method, c.url, got)
		}
	}
}

func TestRouter(t *testing.T) {
	r := router{[]string{"/users/{user}", "/users/new"}}
	for p, want := range map[string]string{"/users/new": "/users/new", "/users/ana/": "/users/{user}",
		"/bills/12": "/bills/{id}", "/": "/", "": "/"} {
		if got := r.of(p); got != want {
			t.Errorf("%q = %q, want %q", p, got, want)
		}
	}
}

// A copy that may change is visited whole: there a link that deletes is one more path.
func TestCopyIsVisitedWhole(t *testing.T) {
	v := &visitor{opt: Options{Copy: true}}
	if v.proven() != nil {
		t.Error("a copy has no closed doors")
	}
	open := (&visitor{opt: Options{Reads: map[string]bool{"/a/{id}": true, "/a/{id}/x": false}}}).proven()
	for p, want := range map[string]bool{"/": true, "/login": true, "/a/1": true, "/a/1/x": false, "/unknown": false} {
		if open(p) != want {
			t.Errorf("%s = %v", p, open(p))
		}
	}
}

// The time of the visit ends, and what was seen until then is kept.
func TestLimitKeepsWhatWasSeen(t *testing.T) {
	reads, links := map[string]bool{}, ""
	for i := range 200 {
		reads[fmt.Sprintf("/p%d", i)] = true
		links += fmt.Sprintf("<a href=/p%d>p%d</a> ", i, i)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprint(w, "<h1>Page</h1>"+links)
	}))
	defer srv.Close()
	res, err := Explore(t.Context(), Options{URL: srv.URL, Reads: reads, Limit: 4 * time.Second})
	if errors.Is(err, ErrNoBrowser) {
		t.Skip(err)
	}
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Pages) == 0 || len(res.Pages) >= 200 || len(res.Notes) != 1 ||
		!strings.Contains(res.Notes[0], "time for the visit") {
		t.Errorf("pages = %d, notes = %v", len(res.Pages), res.Notes)
	}
}

// A button of the menu that does nothing is tried in two screens, and not in each one of the system.
func TestIdleButtonsAreNotTriedAgain(t *testing.T) {
	i, box := idle{}, []int{1, 2, 3, 4}
	if i.known("/a", "button:Theme", box) {
		t.Error("nobody tried it")
	}
	i.note("/a", "button:Theme", box)
	if !i.known("/a", "button:Theme", box) || i.known("/b", "button:Theme", box) {
		t.Error("one screen says nothing of the others")
	}
	i.note("/b", "button:Theme", box)
	if !i.known("/c", "button:Theme", box) || i.known("/c", "button:Theme", []int{9, 9, 3, 4}) {
		t.Error("only the button in the same place is the one of the menu")
	}
}

// A system with several logins: the first one is of others, and the form to register is no login.
func TestEnterLooksForItsLogin(t *testing.T) {
	form := func(to, more string) string {
		return `<h1>Form</h1><form method=post action=` + to + `><input name=email>` +
			`<input name=password type=password>` + more +
			`<button>Go</button></form>`
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		page := `<h1>Home</h1><a href=/staff/login>Staff</a> <a href=/auth/register>Join</a> ` +
			`<a href=/people/login>People</a>`
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/people/login" && r.FormValue("password") == "right":
			page = "<h1>Welcome</h1>"
		case r.Method == http.MethodPost && r.URL.Path == "/auth/register":
			t.Error("the user was registered")
		case r.URL.Path == "/auth/register":
			page = form("/auth/register", "<input type=password name=again>")
		case r.URL.Path != "/":
			page = form(r.URL.Path, "")
		}
		_, _ = fmt.Fprint(w, page)
	}))
	defer srv.Close()
	reads := map[string]bool{"/staff/login": true, "/people/login": true, "/auth/register": true}
	res, err := Explore(t.Context(), Options{URL: srv.URL, Reads: reads,
		Users: []User{{Role: "person", User: "a@b.c", Password: "right"}}})
	if errors.Is(err, ErrNoBrowser) {
		t.Skip(err)
	}
	if err != nil || !slices.Contains(res.Roles, "person") {
		t.Errorf("roles = %v, notes = %v, %v", res.Roles, res.Notes, err)
	}
}
