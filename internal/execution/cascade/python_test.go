package cascade

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

func day(t *testing.T, s string) time.Time {
	t.Helper()
	d, err := time.Parse(time.DateOnly, s)
	require.NoError(t, err)
	return d
}

// python configures one component with those files and returns it.
func python(t *testing.T, framework string, commit time.Time, files map[string]string) recipe.Component {
	t.Helper()
	rc := recipe.Recipe{Components: []recipe.Component{
		{Name: "app", Path: ".", Language: "python", Framework: framework}}}
	configurePython(&rc, Input{Target: sandbox.Target{SrcDir: write(t, t.TempDir(), files)}, CommitDate: commit})
	return rc.Components[0]
}

const (
	managePy  = "from django.core.management import execute_from_command_line\n"
	runDjango = "python manage.py migrate --noinput --run-syncdb && python manage.py runserver 0.0.0.0:$PORT --noreload"
	runFlask  = "python -m flask run --host 0.0.0.0 --port $PORT"
)

// HU-EJE-02: a project without manifest gets the packages of its code, of the time of the Django that created it, and
// takes its Python along, since Railpack does not see that it needs one.
func TestEJE02_InstallsWithoutManifest(t *testing.T) {
	files := map[string]string{"manage.py": managePy, "site/settings.py": "'''using Django 3.2.5'''\nimport oddlib\n"}
	c := python(t, "django", day(t, "2024-05-01"), files)
	assert.Equal(t, "python@3.9", c.BuildEnv["RAILPACK_PACKAGES"])
	install := "env CFLAGS=-fpermissive /app/.venv/bin/uv pip install --python /app/.venv/bin/python " +
		"--exclude-newer 2022-10-02 "
	assert.Equal(t, ownPython+" && /app/.venv/bin/pip install uv && "+install+"Django==3.2.*",
		c.BuildEnv[railpackInstallCmd])
	assert.Equal(t, runDjango, c.BuildEnv[railpackStartCmd])
	assert.Contains(t, c.Env["PATH"], "/app/.venv/bin:")

	c = python(t, "flask", time.Time{}, map[string]string{"app.py": "from flask import Flask\napp = Flask(__name__)\n"})
	assert.Equal(t, ownPython+" && /app/.venv/bin/pip install flask", c.BuildEnv[railpackInstallCmd])
	assert.Equal(t, "app", c.Env["FLASK_APP"])

	c = python(t, "django", time.Time{}, map[string]string{"manage.py": managePy,
		"requirements/base.txt": "Django==5.1\n"})
	assert.Contains(t, c.BuildEnv[railpackInstallCmd], "pip install -r requirements/base.txt")
	assert.NotContains(t, c.BuildEnv[railpackInstallCmd]+c.BuildEnv[railpackStartCmd], "<")
}

// HU-EJE-06: Django starts with its own server when no other one is installed or its folder is not the root.
func TestEJE06_StartsDjango(t *testing.T) {
	for name, c := range map[string]struct {
		files map[string]string
		want  string
	}{
		"no gunicorn": {map[string]string{"requirements.txt": "Django==5.1\n# gunicorn\n",
			"manage.py": managePy}, runDjango},
		"static": {map[string]string{"requirements.txt": "Django\n", "manage.py": managePy,
			"x/settings.py": "INSTALLED_APPS = ['django.contrib.staticfiles']\n"}, runDjango + " --insecure"},
		"subfolder": {map[string]string{"requirements.txt": "Django\ngunicorn\n", "source/manage.py": managePy},
			"cd source && " + runDjango},
		"gunicorn": {map[string]string{"requirements.txt": "-r base.txt\n", "base.txt": "Django\ngunicorn==20.1\n",
			"manage.py": managePy}, ""},
		"procfile": {map[string]string{"requirements.txt": "Django\n", "source/manage.py": managePy,
			"Procfile": "web: sh start.sh\n"}, ""},
		"procfile without its server": {map[string]string{"requirements.txt": "Django\n", "manage.py": managePy,
			"Procfile": "web: gunicorn x.wsgi\n"}, runDjango},
		"railpack.json": {map[string]string{"requirements.txt": "Django\n", "manage.py": managePy,
			"railpack.json": "{}"},
			""},
	} {
		assert.Equal(t, c.want, python(t, "django", time.Time{}, c.files).BuildEnv[railpackStartCmd], name)
	}
}

// HU-EJE-06: Flask starts with its command when the project gives no other that works; what works today stays.
func TestEJE06_StartsFlask(t *testing.T) {
	const app = "app = Flask(__name__)\n"
	for name, c := range map[string]struct {
		files         map[string]string
		command, flag string
	}{
		"no main file": {map[string]string{"manage.py": "app = create_app('development')\n"}, runFlask, "manage"},
		"flaskenv": {map[string]string{".flaskenv": "FLASK_APP=shop\nFLASK_ENV=development",
			"Procfile": "web: gunicorn x:app\n"},
			runFlask, "shop"},
		"procfile without its server": {map[string]string{"Procfile": "web: gunicorn -w 4 x.y:app\n"},
			runFlask, "x.y:app"},
		"only its machine": {map[string]string{"app.py": app + "app.run()\n"}, runFlask, "app"},
		"every address":    {map[string]string{"app.py": app + "app.run(host='0.0.0.0')\n"}, "", ""},
		"gunicorn": {map[string]string{"app.py": app, "requirements.txt": "Flask\ngunicorn\n"}, "",
			""},
		"procfile": {map[string]string{"x.py": app, "requirements.txt": "Flask\ngunicorn\n",
			"Procfile": "web: gunicorn x:app\n"}, "", ""},
		"migrations": {map[string]string{"app.py": app, "migrations/versions/a.py": ""},
			"python -m flask db upgrade; " + runFlask, "app"},
		"unknown": {map[string]string{"x.py": "print(1)\n"}, "", ""},
	} {
		if c.files["requirements.txt"] == "" {
			c.files["requirements.txt"] = "Flask\n"
		}
		got := python(t, "flask", time.Time{}, c.files)
		assert.Equal(t, c.command, got.BuildEnv[railpackStartCmd], name)
		assert.Equal(t, c.flag, got.Env["FLASK_APP"], name)
	}
}

func TestPythonOfADate(t *testing.T) {
	for date, want := range map[string]string{"2015-01-01": "3.9", "2022-10-03": "3.9", "2022-10-04": "3.10",
		"2024-05-01": "3.11", "2030-01-01": "3.13"} {
		assert.Equal(t, want, pythonOf(day(t, date)), date)
	}
	assert.Equal(t, "3.13", pythonOf(time.Time{}))
	commit := day(t, "2026-01-01")
	assert.Equal(t, "2024-05-01", timeOf("flask==3.0.0\ncertifi==2023.11.17\n", commit).Format(time.DateOnly))
	assert.Equal(t, commit, timeOf("flask>=1.0\n", commit))
}

// launcher fails with each failure, in order, and then works; it keeps what it was asked to build.
type launcher struct {
	failures []*sandbox.Failure
	built    []recipe.Component
}

func (l *launcher) Build(_ context.Context, _ sandbox.Target, rc recipe.Recipe) error {
	l.built = append(l.built, rc.Clone().Components[0])
	if len(l.failures) == 0 {
		return nil
	}
	f := l.failures[0]
	l.failures = l.failures[1:]
	return f
}

func (l *launcher) Up(context.Context, sandbox.Target, recipe.Recipe) (*sandbox.Running, error) {
	return &sandbox.Running{}, nil
}

func (l *launcher) Down(context.Context, sandbox.Target, recipe.Recipe) error { return nil }

func failed(stage, log string) *sandbox.Failure {
	return &sandbox.Failure{Stage: stage, Component: "app", Log: log, Err: sandbox.ErrBuild}
}

// HU-EJE-02: a Python component that fails is tried once more with the packages and the Python of its time, before the
// repair agent, and goes back when that is worse. Without a date, or when a variable is missing, it is not tried.
func TestEJE02_PackagesOfTheTime(t *testing.T) {
	run := func(commit time.Time, files map[string]string, failures ...*sandbox.Failure) (*launcher, error) {
		l := &launcher{failures: failures}
		_, err := Cascade{Launcher: l}.Run(context.Background(), Input{CommitDate: commit,
			Target: sandbox.Target{Project: "p", SrcDir: write(t, t.TempDir(), files)}})
		return l, err
	}
	commit := day(t, "2022-01-10")
	files := map[string]string{"requirements.txt": "Flask>=1.1\nPillow==7.1.1\npsycopg2==2.7.3\n",
		"app.py": "app = Flask(__name__)\n"}

	l, err := run(commit, files, failed(sandbox.StageBuild, "error"))
	require.NoError(t, err)
	require.Len(t, l.built, 2)
	env := l.built[1].BuildEnv
	assert.Equal(t, "3.9", env["RAILPACK_PYTHON_VERSION"])
	assert.Contains(t, env[railpackInstallCmd], "--exclude-newer 2022-01-11 -r requirements.txt")
	assert.Contains(t, env[railpackInstallCmd], "UV_OVERRIDE")
	assert.Contains(t, env["RAILPACK_DEPLOY_APT_PACKAGES"], "libxcb1")

	l, err = run(commit, files, failed(sandbox.StageStart, "ImportError"), failed(sandbox.StageBuild, "error"))
	require.ErrorIs(t, err, ErrNotStarted)
	assert.Contains(t, err.Error(), sandbox.StageStart+" of app", "the first failure, which is nearer to work")
	assert.Len(t, l.built, 2, "once")

	l, _ = run(time.Time{}, files, failed(sandbox.StageBuild, "error"))
	assert.Len(t, l.built, 1)
	l, _ = run(commit, files, failed(sandbox.StageStart, "KeyError: 'SECRET_KEY'"))
	assert.Len(t, l.built, 1)
	l, _ = run(day(t, "2026-01-01"), map[string]string{"requirements.txt": "numpy==2.3.1\n"},
		failed(sandbox.StageBuild, "error"))
	assert.Len(t, l.built, 1, "nothing would change")
}

// HU-EJE-02: a Pipfile is installed from its lock, since the tool that reads it needs a newer Python.
func TestEJE02_PinsOfPipfile(t *testing.T) {
	dir := write(t, t.TempDir(), map[string]string{"Pipfile": "[packages]\nflask = \"*\"\n",
		"Pipfile.lock": `{"default":{"flask":{"version":"==1.1.2"},"colorama":{"version":"==0.4",` +
			`"markers":"sys_platform == 'win32'"},"click":{"version":"==7.1.1"}}}`})
	assert.Equal(t, "click==7.1.1 flask==1.1.2", eraPackages(dir))
	assert.Empty(t, eraPackages(write(t, t.TempDir(), map[string]string{"Pipfile": "",
		"Pipfile.lock": `{"default":{"x":{"git":"https://example.test/x"}}}`})))
	assert.Empty(t, eraPackages(write(t, t.TempDir(), map[string]string{"pyproject.toml": "dependencies = []\n",
		"poetry.lock": ""})))
}

// HU-EJE-02: a known package that the project does not find when it starts is installed, once each.
func TestEJE02_InstallsWhatTheManifestForgot(t *testing.T) {
	src := write(t, t.TempDir(), map[string]string{"requirements.txt": "Flask\n"})
	rc := recipe.Recipe{Components: []recipe.Component{{Name: "app", Path: ".", Language: "python"}}}
	add := func(log string) bool {
		return Cascade{}.addMissing(context.Background(), src, &rc, failed(sandbox.StageStart, log))
	}
	assert.True(t, add("ModuleNotFoundError: No module named 'yaml'"))
	assert.Equal(t, newVenv+" && /app/.venv/bin/pip install -r requirements.txt && /app/.venv/bin/pip install PyYAML",
		rc.Components[0].BuildEnv[railpackInstallCmd])
	assert.False(t, add("ModuleNotFoundError: No module named 'yaml'"))
	assert.False(t, add("ModuleNotFoundError: No module named 'werkzeug.contrib'"))
	assert.False(t, add("ModuleNotFoundError: No module named 'whatisthis'"))
	assert.True(t, add("Exception: Install 'email_validator' for email validation support."))
}

// E-82: a package that the project forgot is installed with its list of requirements when the list fixes a version, so
// pip does not raise the Django that the project fixes; also when the version is fixed in a list that it includes.
func TestE82_MissingPackageWithTheRequirements(t *testing.T) {
	for files, list := range map[string]map[string]string{
		"requirements.txt":       {"requirements.txt": "Django==4.1.7\n"},
		"requirements/prod.txt":  {"requirements/prod.txt": "-r base.txt\n", "requirements/base.txt": "django<5\n"},
		"requirements/plain.txt": {"requirements/plain.txt": "Django\n"},
	} {
		src := write(t, t.TempDir(), list)
		install := newVenv + " && " + venvBin + "/pip install -r " + files
		rc := recipe.Recipe{Components: []recipe.Component{{Name: "app", Path: ".", Language: "python",
			BuildEnv: map[string]string{railpackInstallCmd: install}}}}

		assert.True(t, Cascade{}.addMissing(context.Background(), src, &rc,
			failed(sandbox.StageStart, "ModuleNotFoundError: No module named 'yaml'\n")))

		want := install + " && " + venvBin + "/pip install -r " + files + " PyYAML"
		if files == "requirements/plain.txt" {
			want = install + " && " + venvBin + "/pip install PyYAML" // it fixes nothing
		}
		assert.Equal(t, want, rc.Components[0].BuildEnv[railpackInstallCmd], files)
	}
}

// E-82: the joint installation keeps the options of the one of the list.
func TestE82_JointInstallationKeepsTheOptions(t *testing.T) {
	src := write(t, t.TempDir(), map[string]string{"requirements.txt": "celery==4.3.0\n"})
	install := "env CFLAGS=-fpermissive " + venvBin + "/pip install --use-pep517 -r requirements.txt"
	assert.Equal(t, install, withList(newVenv+" && "+install, src))
}
