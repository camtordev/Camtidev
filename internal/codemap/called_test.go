package codemap

import (
	"os"
	"path/filepath"
	"testing"
)

// What a screen does by itself is looked for inside the functions that it calls: neither an innocent name hides a
// write, nor a name such as remove_junk is one.
func TestReadsFollowTheFunctions(t *testing.T) {
	dir := t.TempDir()
	for name, text := range map[string]string{
		"lib.php": `<?php
function remove_junk($s) { return htmlspecialchars(strip_tags($s)); }
function note_visit($id) { bump($id); }
function bump($id) { global $db; $db->query("UPDATE pages SET seen = seen + 1 WHERE id = " . $id); }
function delete_old($t) { global $db; $sql = "DELETE FROM " . $db->escape($t); return $db->query($sql); }
function need_level($n) { if (!$_SESSION['user']) { redirect('index.php'); } }
`,
		"layouts/header.php": "<!doctype html><html><body>",
		"list.php": "<?php require 'lib.php'; need_level(1); include 'layouts/header.php'; ?>" +
			"<h1><?= remove_junk($x) ?></h1>",
		"seen.php":  "<?php require 'lib.php'; note_visit(3); include 'layouts/header.php'; ?><h1>Page</h1>",
		"clean.php": "<?php require 'lib.php'; delete_old('a'); include 'layouts/header.php'; ?><h1>Done</h1>",
	} {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	m, err := Read(dir)
	if err != nil {
		t.Fatal(err)
	}
	reads := m.Reads()
	for p, want := range map[string]bool{"/list.php": true, "/seen.php": false, "/clean.php": false} {
		if got, ok := reads[p]; !ok || got != want {
			t.Errorf("%s = %v, %v; want %v", p, got, ok, want)
		}
	}
	for _, r := range m.Routes {
		if r.Path == "/list.php" && (len(r.Guards) != 1 || r.Guards[0] != "need_level(1)") {
			t.Errorf("guards = %v", r.Guards)
		}
	}
}

// The methods of a Livewire component that wait for a click do not run when its page is opened.
func TestOpeningOfAComponent(t *testing.T) {
	body := `class People extends Component {
    public function mount() { $this->all = Person::all(); }
    public function remove($id) { Person::destroy($id); }
    public function render() { return view('people'); }
}`
	if !(&tree{}).onlyReads(opening(body)) {
		t.Errorf("the page only reads:\n%s", opening(body))
	}
	if (&tree{}).onlyReads(body) {
		t.Error("the component writes")
	}
	// Nobody knows whose function render is in res.render(), and a library can have one with that name.
	other := &tree{funcs: map[string][]string{"render": {"function render(){ parent.delete(a) }"}}}
	if !other.onlyReads("res.render('home')") || other.onlyReads("render('home')") {
		t.Error("only the functions of the project are followed")
	}
}

// The component that a route shows runs in the browser: its method store() is not the function store of the server.
func TestReadsLeaveOutTheComponent(t *testing.T) {
	m := &Map{tree: &tree{funcs: map[string][]string{"store": {"function store() { Contact::create($x); }"}}},
		Routes: []Route{{Method: "GET", Path: "/new", Page: true, stack: "laravel",
			body: "return Inertia::render('New');\n" +
				"<template><form @submit.prevent=\"store\"></form></template>\n" +
				"<script>\nexport default { methods: {\n" +
				"  store() { this.form.post('/contacts') } } }\n</script>"}}}
	if !m.Reads()["/new"] {
		t.Error("the screen only shows a form")
	}
}

// A link can give an order in plain PHP: it is not a screen, and what it changes is known.
func TestOrderOfALinkInPHP(t *testing.T) {
	m := mapOf(t, map[string]string{"index.php": "<html><a href='delete_item.php?id=1'>Delete</a></html>",
		"delete_item.php": "<?php require 'lib.php'; " +
			"if (delete_by_id('items', $_GET['id'])) { redirect('index.php'); }",
		"lib.php":         "<?php function delete_by_id($t, $id) { global $db; $db->query('x'); }"})
	for _, r := range m.Routes {
		if r.Path == "/delete_item.php" {
			if r.Page || len(r.Effects) != 1 || r.Effects[0] != "delete items" || m.Reads()[r.Path] {
				t.Errorf("route = %+v", r)
			}
			return
		}
	}
	t.Error("the order was not found")
}
