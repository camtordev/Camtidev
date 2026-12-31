package codemap

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// A quote inside a regular expression opens no text, and a function that cleans a value draws nothing: with either
// mistake the reader wrote a function inside itself without end.
func TestHTMLWithAFunctionThatCleansValues(t *testing.T) {
	dir := t.TempDir()
	for name, text := range map[string]string{
		"package.json": `{"dependencies":{"express":"4"}}`,
		"server.js": "const app = require('express')();\nconst views = require('./views');\n" +
			"app.get('/people/new', (req, res) => res.send(views.person(req.query)));\n",
		"views.js": "function esc(v) {\n  return String(v).replace(/</g, '&lt;').replace(/\"/g, '&quot;')" +
			".replace(/'/g, '&#39;');\n}\n" +
			"function field(name, label, value, attrs) {\n" +
			"  return `<label for=\"f-${name}\">${esc(label)}</label><input id=\"f-${name}\" name=\"${name}\" ` +\n" +
			"    `value=\"${esc(value)}\" ${attrs}>`;\n}\n" +
			"function person(v) {\n  return `<h1>New person</h1><form method=\"post\" action=\"/people\">` +\n" +
			"    field('name', 'Name', v.name, 'required maxlength=\"80\"') +\n" +
			"    field('email', 'Mail', v.email, 'type=\"email\"') + `</form>`;\n}\n" +
			"module.exports = { person };\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	start := time.Now()
	m, err := Read(dir)
	if err != nil {
		t.Fatal(err)
	}
	if d := time.Since(start); d > 5*time.Second {
		t.Errorf("two small files took %s", d)
	}
	got := map[string]string{}
	for _, r := range m.Routes {
		for _, f := range r.Forms {
			for _, x := range f.Fields {
				got[x.Name] = x.Label
			}
		}
	}
	if got["name"] != "Name" || got["email"] != "Mail" {
		t.Errorf("fields = %v", got)
	}
}
