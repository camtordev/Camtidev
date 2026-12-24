package cascade

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

// HU-EJE-02: the packages of Python that use a library of the system bring it, and the ones that Railpack finds stay.
func TestEJE02_LibrariesOfPythonPackages(t *testing.T) {
	for name, c := range map[string]struct {
		files map[string]string
		want  string
	}{
		"requirements": {map[string]string{"requirements.txt": "Django==3.1\npython-magic==0.4\n"}, "... libmagic1"},
		"pyproject": {map[string]string{"pyproject.toml": "dependencies = [\n  \"python-ldap>=3\",\n]"},
			"... libldap2-dev libsasl2-dev"},
		"another name": {map[string]string{"requirements.txt": "python-magic-bin==0.4\nopencv-python-headless\n"}, ""},
		"comment":      {map[string]string{"requirements.txt": "# WeasyPrint\nDjango\n"}, ""},
	} {
		assert.Equal(t, c.want, python(t, "", time.Time{}, c.files).BuildEnv["RAILPACK_DEPLOY_APT_PACKAGES"], name)
	}
	c := python(t, "", time.Time{}, map[string]string{"requirements.txt": "WeasyPrint==52.3\n"})
	assert.Contains(t, c.BuildEnv["RAILPACK_DEPLOY_APT_PACKAGES"], "libpangocairo-1.0-0 libharfbuzz-subset0 libcairo2")
}

// HU-EJE-02: a library of the system that a program does not find when it is built or started is installed, once.
func TestEJE02_LibraryNamedByTheFailure(t *testing.T) {
	rc := recipe.Recipe{Components: []recipe.Component{{Name: "app", Language: "python"},
		{Name: "web", Language: "php"}}}
	f := &sandbox.Failure{Stage: sandbox.StageStart, Component: "app",
		Log: "ImportError: libGL.so.1: cannot open shared object file: No such file or directory"}
	assert.True(t, (Cascade{}).addMissingLibrary(context.Background(), &rc, f))
	assert.Equal(t, "... libgl1", rc.Components[0].BuildEnv["RAILPACK_DEPLOY_APT_PACKAGES"])
	assert.False(t, (Cascade{}).addMissingLibrary(context.Background(), &rc, f))
	f.Component = "web"
	assert.False(t, (Cascade{}).addMissingLibrary(context.Background(), &rc, f))
}

// HU-EJE-02: the version of Python is one that the pyproject.toml of the project accepts; what the project fixes in
// another file, and the one of Railpack when it is accepted, stay.
func TestEJE02_PythonThatTheProjectRequires(t *testing.T) {
	for accepted, want := range map[string]string{`requires-python = ">=3.14"`: "3.14", `requires-python = ">=3.9"`: "",
		`requires-python = ">=3.9,<3.12"`: "3.11", `python = "^3.8,<3.11"`: "3.10",
		`requires-python = "~=3.10.0"`: "3.10",
		`requires-python = "==3.12.*"`: "3.12", `requires-python = ">=2.7,<3"`: ""} {
		c := python(t, "", time.Time{}, map[string]string{"pyproject.toml": accepted + "\n"})
		assert.Equal(t, want, c.BuildEnv["RAILPACK_PYTHON_VERSION"], accepted)
	}
	c := python(t, "", time.Time{}, map[string]string{"pyproject.toml": "requires-python = \">=3.14\"\n",
		".python-version": "3.14.1\n"})
	assert.Empty(t, c.BuildEnv)
}

// HU-EJE-06: gunicorn starts in the folder of the application when its configuration names one of another image.
func TestEJE06_FolderOfGunicorn(t *testing.T) {
	const server = " && python manage.py migrate --noinput && gunicorn --bind 0.0.0.0:$PORT x.wsgi:application"
	for config, want := range map[string]string{"chdir = '/code'\n": "mkdir -p / && ln -sfn /app /code" + server,
		"chdir = \"/srv/x/src\"\n": "mkdir -p /srv/x && ln -sfn /app/src /srv/x/src" + server,
		"chdir = '/app/src'\n":     "", "# chdir = '/code'\n": "", "chdir = 'src'\n": ""} {
		c := python(t, "django", time.Time{}, map[string]string{"gunicorn.conf.py": config, "src/a.py": "",
			"requirements.txt": "gunicorn\n",
			"manage.py":        managePy + "os.environ.setdefault('DJANGO_SETTINGS_MODULE', 'x.settings.prod')\n",
			"x/settings.py":    "WSGI_APPLICATION = 'x.wsgi.application'\n"})
		assert.Equal(t, want, c.BuildEnv[railpackStartCmd], config)
		assert.Equal(t, want != "", c.Env["DJANGO_SETTINGS_MODULE"] == "x.settings.prod", config)
	}
	c := python(t, "django", time.Time{}, map[string]string{"requirements.txt": "gunicorn\n", "src/manage.py": managePy,
		"Procfile": "web: gunicorn --chdir /code/src x.wsgi\n"})
	assert.Equal(t, "gunicorn --chdir /app/src x.wsgi", c.BuildEnv[railpackStartCmd])
}
