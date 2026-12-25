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

// accepting are views whose blocks go on instead of refusing, beside others that do refuse.
const accepting = `
request = User = flash = redirect = login_user = db = search = None

def login():
    user = User.query.filter_by(email=request.form["email"]).first()
    if user:
        login_user(user)
        flash("Hello")
        return redirect("/")
    flash("Wrong")

def welcome():
    user = User.query.filter_by(email=request.form["email"]).first()
    if user:
        flash("Welcome back")

def saves():
    password = request.form["password"]
    if len(password) >= 8:
        db.session.add(password)
        return redirect("/")
    flash("Short", "error")

def goes_on():
    if len(request.form["code"]) > 3:
        return redirect("/next")

def either():
    if request.form["kind"]:
        name = request.form["a"]
    else:
        name = request.form["b"]
    if not name:
        flash("No", "error")

def twice():
    user = User.query.filter_by(email=request.form["email"]).first()
    if user:
        flash("Taken", "error")
    user = User.query.filter_by(username=request.form["username"]).first()
    if user:
        flash("Taken", "error")

def refuses():
    name = request.form["name"]
    if not name:
        flash("Name is required!")
    if len(name) > 50:
        return "Too long", 400
    if len(request.form["code"]) < 3:
        raise ValueError(request.form.get("code"))
    user = User.query.filter_by(name=name).first()
    if user:
        flash("That name already exists")
        return redirect("/")

def rule(kind, *params):
    return dict(kind=" ".join([kind] + [str(p) for p in params]))

for view in (login, welcome, saves, goes_on, either, twice, refuses):
    print(view.__name__, [(f["name"], [r["kind"] for r in f["rules"]]) for f in checked(view, None)])
`

// CA-ANA-04.1: a block of a Python view that signs in, saves or goes on refuses nothing, and a variable that is used
// for two queries is read as the last one before its check.
func TestANA04_1_PythonBlocksThatAccept(t *testing.T) {
	assert.Equal(t, "login []\nwelcome []\nsaves []\ngoes_on []\neither []\n"+
		"twice [('email', ['unique']), ('username', ['unique'])]\n"+
		"refuses [('code', ['minLength 3']), ('name', ['required', 'maxLength 50', 'unique'])]\n",
		checkedViews(t, accepting))
}

// forbidding are views that refuse who is on a list, beside one that refuses a repeated name.
const forbidding = `
request = BannedUser = BlockedEmail = Bank = flash = None

def banned():
    if BannedUser.query.filter_by(email=request.form["email"]).first():
        flash("You cannot enter", "danger")

def blocked():
    found = BlockedEmail.objects.filter(address=request.POST["email"]).exists()
    if found:
        flash("No", "error")

def bank():
    if Bank.query.filter_by(name=request.form["name"]).first():
        flash("Taken", "error")

def rule(kind, *params):
    return dict(kind=kind)

for view in (banned, blocked, bank):
    print(view.__name__, [(f["name"], [r["kind"] for r in f["rules"]]) for f in checked(view, None)])
`

// CA-ANA-04.1: a value that must not be on a list of forbidden ones is not a unique one.
func TestANA04_1_PythonListsOfForbiddenValues(t *testing.T) {
	assert.Equal(t, "banned []\nblocked []\nbank [('name', ['unique'])]\n", checkedViews(t, forbidding))
}

// checkedViews returns what some views print after the script that reads their checks.
func checkedViews(t *testing.T, views string) string {
	t.Helper()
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
	return string(out)
}
