package cascade

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

func write(t *testing.T, dir string, files map[string]string) string {
	t.Helper()
	for name, content := range files {
		p := filepath.Join(dir, name)
		require.NoError(t, os.MkdirAll(filepath.Dir(p), 0o750))
		require.NoError(t, os.WriteFile(p, []byte(content), 0o600))
	}
	return dir
}

func TestComposerConstraints(t *testing.T) {
	for constraint, want := range map[string][]string{
		"^8.0.2":           {"8.2", "8.3", "8.4", "8.5"},
		"~8.3.0 || ~8.4.0": {"8.3", "8.4"},
		"^7.4|^8.0":        {"8.2", "8.3", "8.4", "8.5"},
		">=8.1 <8.4":       {"8.2", "8.3"},
		">=8.1,<8.3.5":     {"8.2", "8.3"},
		"8.2.*":            {"8.2"},
		"8.2 - 8.4":        {"8.2", "8.3", "8.4"},
		"*":                {"8.2", "8.3", "8.4", "8.5"},
		"^7.1":             nil,
		"~8.2":             {"8.2", "8.3", "8.4", "8.5"},
		"!=8.2.0 >=8.2":    {"8.2", "8.3", "8.4", "8.5"},
	} {
		var got []string
		for _, v := range phpVersions {
			if v.satisfies(constraint) {
				got = append(got, v.String())
			}
		}
		assert.Equal(t, want, got, constraint)
	}
}

// HU-EJE-02: the locked packages decide the version of PHP and its extensions, and the driver of the sandbox database
// is always there: composer.json alone gave 8.2 to a project with a package that needs 8.3 and zip.
func TestEJE02_PHPOfTheLockedPackages(t *testing.T) {
	src := write(t, t.TempDir(), map[string]string{
		"composer.json": `{"require":{"php":"^8.2","ext-gd":"*"}}`,
		"composer.lock": `{"packages":[{"require":{"php":"~8.3.0 || ~8.4.0","ext-zip":"*","ext-json":"*"}}],` +
			`"packages-dev":[{"require":{"php":"^8.1"}}]}`})
	rc := recipe.Recipe{Components: []recipe.Component{{Name: "app", Path: ".", Language: "php"},
		{Name: "web", Path: ".", Language: "javascript"}},
		Services: []recipe.Service{{Name: "db", Engine: sandbox.EnginePostgres}}}

	configurePHP(&rc, src)

	assert.Equal(t, map[string]string{"RAILPACK_PACKAGES": "php@8.3", "RAILPACK_PHP_EXTENSIONS": "gd,pdo_pgsql,zip"},
		rc.Components[0].BuildEnv)
	assert.Empty(t, rc.Components[1].BuildEnv)
}

// HU-EJE-02: a requirements.txt that includes others is installed with the whole project, and its programs are in the
// path; one that does not is left to Railpack.
func TestEJE02_IncludedRequirements(t *testing.T) {
	src := write(t, t.TempDir(), map[string]string{"a/requirements.txt": "-r requirements/common.txt\npsycopg2\n",
		"b/requirements.txt": "flask==3.0\n# -r not an include\n"})
	rc := recipe.Recipe{Components: []recipe.Component{{Name: "a", Path: "a", Language: "python"},
		{Name: "b", Path: "b", Language: "python"}}}

	installIncludedRequirements(&rc, src)

	assert.Contains(t, rc.Components[0].BuildEnv["RAILPACK_INSTALL_CMD"],
		"/app/.venv/bin/pip install -r requirements.txt")
	assert.Regexp(t, `^/app/\.venv/bin:/mise/shims:`, rc.Components[0].Env["PATH"])
	assert.Empty(t, rc.Components[1].BuildEnv)
	assert.Empty(t, rc.Components[1].Env)
}

// CA-EJE-03.1: the repair agent reads the manifests, never a .env, and each file only up to its limit.
func TestEJE03_1_ManifestsOfTheRepair(t *testing.T) {
	src := write(t, t.TempDir(), map[string]string{"api/requirements.txt": "Flask==0.10.1\n",
		"api/.env": "KEY=secret\n", "api/runtime.txt": "python-2.7.11\n"})

	got := manifests(src, recipe.Recipe{Components: []recipe.Component{{Name: "api", Path: "api"}}})

	assert.Equal(t, "BEGIN MANIFEST api/requirements.txt\nFlask==0.10.1\n\nEND MANIFEST\n"+
		"BEGIN MANIFEST api/runtime.txt\npython-2.7.11\n\nEND MANIFEST\n", got)
	assert.Empty(t, manifests("", recipe.Recipe{}))
}

// HU-EJE-02: when the locked packages are older than every image (laragigs, PHP 8.0) the project decides the version
// and they are resolved again; the limits are ignored only when the project itself is that old.
func TestEJE02_PHPOlderThanEveryImage(t *testing.T) {
	build := func(own string) map[string]string {
		src := write(t, t.TempDir(), map[string]string{"composer.json": `{"require":{"php":"` + own + `"}}`,
			"composer.lock": `{"packages":[{"require":{"php":">=7.2 <8.2"}}]}`})
		rc := recipe.Recipe{Components: []recipe.Component{{Name: "app", Path: ".", Language: "php"}}}
		configurePHP(&rc, src)
		return rc.Components[0].BuildEnv
	}

	assert.Equal(t, map[string]string{"RAILPACK_PACKAGES": "php@8.2", "BUNJI_COMPOSER_UPDATE": "1"}, build("^8.0.2"))
	assert.Equal(t, map[string]string{"RAILPACK_PACKAGES": "php@8.2", "BUNJI_COMPOSER_UPDATE": "1",
		"COMPOSER_IGNORE_PLATFORM_REQS": "1"}, build("^7.1"))
}

func TestOnlyServer(t *testing.T) {
	php := Component{Language: "php", Framework: "laravel"}
	assert.Equal(t, "laravel", onlyServer(Report{Components: []Component{php, {Framework: "vite"}}}))
	assert.Empty(t, onlyServer(Report{Components: []Component{php, {Language: "python", Framework: "django"}}}))
}
