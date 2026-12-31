package codemap

import "testing"

func TestOpening(t *testing.T) {
	for name, c := range map[string]struct {
		body string
		want bool
	}{
		"form of Flask": {"def f():\n    if request.method == 'POST':\n        db.session.add(x)\n" +
			"        user.save()\n" +
			"    return render_template('a')", true},
		"valid form": {"def f():\n    if form.validate_on_submit():\n        user.save()\n" +
			"    return render_template('a')",
			true},
		"only GET": {"def f(request):\n    if request.method == 'GET':\n        return render(request, 'a')\n" +
			"    item.delete()", true},
		"class of Django": {"class A(View):\n    def get(self, r):\n        return render(r)\n    " +
			"def post(self, r):\n        x.save()", true},
		"PHP":              {"<?php\nif (isset($_POST['a'])) {\n  $q = \"DELETE FROM users\";\n}\necho 'x';", true},
		"writes at once":   {"def f():\n    item.delete()\n    return render_template('a')", false},
		"its own function": {"public function show() {\n  $this->markAsRead($m);\n  return view('a');\n}", false},
		"writes after": {"def f():\n    if request.method == 'POST':\n        a.save()\n    b.save()\n" +
			"    return render_template('a')", false},
	} {
		if got := (&tree{}).onlyReads(opening(c.body)); got != c.want {
			t.Errorf("%s: %v\n%s", name, got, opening(c.body))
		}
	}
}

func TestReadsOfTheRoutes(t *testing.T) {
	m := &Map{tree: &tree{}, Routes: []Route{{Method: "GET", Path: "/a", Page: true, body: "return view('a')"},
		{Method: "GET", Path: "/a/{id}/hapus", body: "return redirect('/a')"},
		{Method: "POST", Path: "/b", body: "x.save()"},
		{Path: "/c", Page: true, stack: "client router", body: "onClick={() => item.delete()}"}}}
	got := m.Reads()
	if !got["/a"] || got["/a/{id}/hapus"] || !got["/c"] {
		t.Errorf("reads = %v", got)
	}
	if _, ok := got["/b"]; ok {
		t.Error("a path that only answers to a form cannot be opened")
	}
}
