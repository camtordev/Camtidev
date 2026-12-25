//go:build integration

package introspect_test

import (
	"io/fs"
	"os"
	"os/exec"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/adapters"
)

// views are a sign-up and a login as the tutorials of Flask write them, and a view that says nothing for sure.
const views = `
request = User = flash = messages = redirect = None

def sign_up():
    email = request.form.get("email").strip()
    name = request.form["name"]
    password1, password2 = 1, 2
    password1 = request.form.get("password1")
    password2 = request.form.get("password2")
    taken = User.query.filter_by(email=email).first()
    if taken:
        flash("In use", category="error")
    elif password1 != password2:
        flash("Different", category="error")
    elif len(name) < 2 or not email:
        flash("Short", category="error")
    elif len(password1) <= 6:
        return "Short"

def login():
    user = User.query.filter_by(email=request.form.get("email")).first()
    if user:
        flash("Welcome", category="success")
    else:
        flash("Wrong", category="error")

def other():
    if len(request.form["a"]) < 3 and request.form["b"]:
        flash("Both", category="error")
    if len(request.args) > 3:
        flash("Many", category="error")

def rule(kind, *params):
    return dict(kind=" ".join([kind] + [str(p) for p in params]))

for view in (sign_up, login, other):
    print(view.__name__, [(f["name"], [r["kind"] for r in f["rules"]]) for f in checked(view, None)])
`

// HU-ANA-03: the rules that a view of Python checks by hand, read by the script that runs inside the application
// (flask-blog).
func TestANA03_ChecksOfAPythonView(t *testing.T) {
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 is not here")
	}
	checks, err := fs.ReadFile(adapters.Files(), "introspection/python_checks.py")
	require.NoError(t, err)
	file := t.TempDir() + "/views.py"
	require.NoError(t, os.WriteFile(file, []byte(string(checks)+views), 0o600))

	out, err := exec.Command(python, "-I", file).CombinedOutput()

	require.NoError(t, err, string(out))
	assert.Equal(t, "sign_up [('email', ['unique', 'required']), ('name', ['minLength 2']), "+
		"('password1', ['minLength 7']), ('password2', ['custom equalTo:password1'])]\nlogin []\nother []\n",
		string(out))
}
