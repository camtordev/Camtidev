package codemap

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func mapOf(t *testing.T, files map[string]string) *Map {
	t.Helper()
	dir := t.TempDir()
	for name, text := range files {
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
	return m
}

func (m *Map) at(p string) Route {
	for _, r := range m.Routes {
		if r.Path == p && r.Page {
			return r
		}
	}
	return Route{}
}

const nextScreen = "export default function Page() { return <h1>Page</h1> }"

// The matcher of the middleware says what it closes, except the entries and what the function treats apart.
func TestNextMiddleware(t *testing.T) {
	files := map[string]string{"next.config.js": "", "app/page.tsx": nextScreen, "app/admin/page.tsx": nextScreen,
		"app/admin/users/[id]/page.tsx": nextScreen, "app/admin/login/page.tsx": nextScreen,
		"app/admin/help/page.tsx": nextScreen,
		"middleware.ts": "import { getToken } from 'next-auth/jwt'\nexport function middleware(req) {\n" +
			"  if (req.nextUrl.pathname === '/admin/help') return\n}\n" +
			"export const config = { matcher: ['/admin/:path*'] }\n"}
	m := mapOf(t, files)
	for p, closed := range map[string]bool{"/": false, "/admin": true, "/admin/users/{id}": true, "/admin/login": false,
		"/admin/help": false} {
		if got := len(m.at(p).Guards) > 0; got != closed {
			t.Errorf("%s closed = %v", p, got)
		}
	}
	files["middleware.ts"] = "import { auth } from './auth'\n" +
		"export const config = { matcher: ['/((?!api|login).*)'] }\n"
	m = mapOf(t, files)
	if len(m.at("/admin").Guards) != 0 || !strings.Contains(strings.Join(m.Missing, " "), "middleware.ts:2") {
		t.Errorf("guards = %v, missing = %v", m.at("/admin").Guards, m.Missing)
	}
}

// A form of a client component has the rules of the schema that it names, wherever it is written.
func TestSchemaOfAClientForm(t *testing.T) {
	m := mapOf(t, map[string]string{"next.config.js": "",
		"lib/login.ts": "import * as yup from 'yup'\nconst loginSchema = yup.object().shape({\n" +
			"  email: yup.string().required().email(),\n  password: yup.string().required().min(6).max(40),\n})\n" +
			"export default loginSchema\n",
		"app/login/page.tsx": "import loginSchema from '../../lib/login'\nexport default function Page() {\n" +
			"  return <Form validationSchema={loginSchema}><input name=\"email\" />" +
			"<input name=\"password\" /></Form>\n}\n"})
	got := map[string]string{}
	for _, f := range m.at("/login").Fields {
		for _, r := range f.Rules {
			got[f.Name+" "+r.Type] = r.Value
		}
	}
	if got["password minLength"] != "6" || got["password maxLength"] != "40" {
		t.Errorf("rules = %v", got)
	}
	if _, ok := got["email required"]; !ok {
		t.Errorf("rules = %v", got)
	}
}

// The screens of the cases of a system of tests are in test_cases.py, which is no test.
func TestNameOfATestIsNotEnough(t *testing.T) {
	m := mapOf(t, map[string]string{
		"app.py": "from flask import Flask\napp = Flask(__name__)\n",
		"test_cases.py": "from app import app\n\n" +
			"@app.route('/cases')\ndef cases():\n    return render_template('a.html')\n",
		"test_app.py": "import pytest\nfrom app import app\n\n" +
			"@app.route('/fake')\ndef fake():\n    return render_template('a.html')\n",
		"templates/a.html": "<h1>Cases</h1>"})
	if !m.at("/cases").Page || m.at("/fake").Page {
		t.Errorf("routes = %+v", m.Paths())
	}
}
