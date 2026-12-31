package codemap

import "testing"

const guarded = `
== urls.py
from django.urls import path
from . import views, staff
urlpatterns = [path('', views.enter, name='enter'), path('stock/', staff.stock, name='stock')]
== views.py
def enter(request):
    return render(request, 'enter.html')
== staff.py
def stock(request):
    if request.method == 'POST':
        size = request.POST.get('size')
        if size == '0':
            messages.error(request, 'The size is wrong')
    return render(request, 'stock.html')
== middleware.py
class Check:
    def process_view(self, request, view, args, kwargs):
        if view.__module__ == 'staff' and not request.user.is_authenticated:
            return redirect(reverse('enter'))
        if view.__module__ == 'views':
            return None
== templates/enter.html
<h1>Enter</h1>
== templates/stock.html
<form method="post"><input name="size"></form>
`

func TestAcceptAsksForProof(t *testing.T) {
	cases := []struct {
		name string
		kind string
		a    Answer
		ok   bool
	}{
		{"proved", "rules", Answer{Field: "size", Type: "custom", Message: "The size is wrong", Line: "staff.py:5"},
			true},
		{"line not sent", "rules", Answer{Field: "size", Type: "custom", Line: "staff.py:90"}, false},
		{"invented field", "rules", Answer{Field: "color", Type: "custom", Line: "staff.py:5"}, false},
		{"invented message", "rules", Answer{Field: "size", Type: "custom", Message: "Too big", Line: "staff.py:5"},
			false},
		{"invented value", "rules", Answer{Field: "size", Type: "max", Value: "77", Line: "staff.py:5"}, false},
		{"guard", "access", Answer{File: "staff.py", Guard: "login", Line: "middleware.py:3"}, true},
		{"file not asked", "access", Answer{File: "other.py", Guard: "login", Line: "middleware.py:3"}, false},
	}
	for _, c := range cases {
		m := project(t, guarded)
		found := false
		for _, g := range m.Gaps() {
			if g.Kind == c.kind {
				found = true
				if why := m.Accept(g, c.a); (why == "") != c.ok {
					t.Errorf("%s: %q", c.name, why)
				}
			}
		}
		if !found {
			t.Errorf("%s: no gap of kind %s", c.name, c.kind)
		}
	}
}

func TestAMiddlewareNeverClosesItsOwnException(t *testing.T) {
	m := project(t, guarded)
	for _, g := range m.Gaps() {
		if g.Kind == "access" {
			_ = m.Accept(g, Answer{File: "views.py", Guard: "login", Line: "middleware.py:5"})
		}
	}
	for _, r := range m.Routes {
		if r.Path == "/" && len(r.Guards) > 0 {
			t.Errorf("the login asks for a login: %v", r.Guards)
		}
	}
}

func TestDatabase(t *testing.T) {
	m := project(t, `
== schema.sql
CREATE TABLE users (id int, email varchar(90) NOT NULL UNIQUE, role varchar(9) CHECK (role IN ('a','b')));
== app.js
const app = require('express')();
app.get('/new', (req, res) => res.render('new'));
app.post('/new', async (req, res) => { await User.create(req.body); });
app.get('/login', (req, res) => res.render('login'));
app.post('/login', async (req, res) => { await User.findOne(req.body); });
== views/new.ejs
<form method="post" action="/new"><input name="email"></form>
== views/login.ejs
<form method="post" action="/login"><input name="email"></form>
`)
	want := map[string]string{"/new": "screen /new email:maxLength90:unique", "/login": "screen /login email"}
	for _, r := range m.Routes {
		if r.Page && say(r) != want[r.Path] {
			t.Errorf("%s", say(r))
		}
	}
}

// A value is proved by its meaning: the same number written in another way or a constant of the code.
func TestProofOfAValue(t *testing.T) {
	code := "MAX_NAME = 40\nother"
	for _, c := range []struct {
		near, value string
		want        bool
	}{
		{"size: { less_than: 3.megabytes }", "3145728", true}, {"in: 0..999_999_999", "999999999", true},
		{"max_size=2 * 1024 * 1024", "2097152", true}, {"max: '5MB'", "5242880", true},
		{"if len(name) > MAX_NAME", "40", true}, {"if len(name) > MAX_NAME", "41", false},
		{"%i[jpeg png]", "jpeg,png", true}, {"%i[jpeg png]", "jpeg,gif", false}, {"size: 3", "3145728", false},
	} {
		if got := hasAll(c.near, code, c.value); got != c.want {
			t.Errorf("%q proves %s = %v", c.near, c.value, got)
		}
	}
	blank := `$errors = $field ." can't be blank.";`
	if !said(blank, "Group Name can't be blank.") || said(blank, "Group Name is too long") {
		t.Error("a message that the code joins is proved by its fixed part")
	}
	if !mentions("Entered Group Level already", "group-level") || mentions("Entered Name", "group-level") {
		t.Error("a name is the same however it is written")
	}
}
