package cascade

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

// HU-EJE-02: a package that asks a question while it is installed stops npm, which names the command and not the script
// as it did before; the system needs only its styles (semantic-ui in myStay).
func TestEJE02_PackageThatAsks(t *testing.T) {
	src := write(t, t.TempDir(), map[string]string{"package.json": "{}"})
	rc := recipe.Recipe{Components: []recipe.Component{{Name: "app", Path: ".", Language: "php",
		BuildEnv: map[string]string{}}}}
	f := &sandbox.Failure{Stage: sandbox.StageBuild, Component: "app",
		Log: "npm error path /app/node_modules/semantic-ui\nnpm error command failed\n" +
			"npm error command sh -c gulp install\nnpm error ? Set-up Semantic UI (Use arrow keys)"}

	assert.True(t, (Cascade{}).adjustNode(context.Background(), src, &rc, f))
	assert.Equal(t, "npm install --ignore-scripts", rc.Components[0].BuildEnv[railpackNpmInstall])
}

// CA-EJE-06.1: Rails needs the address of its database to compile the styles of a project without config/database.yml
// (webauthn-with-devise).
func TestEJE06_1_AddressForTheBuildOfRails(t *testing.T) {
	app := map[string]string{"config/application.rb": "class Application < Rails::Application"}
	dir := write(t, t.TempDir(), app)
	assert.Contains(t, buildRails(dir, "gem 'pg'\ngem 'x'\nsprockets"),
		"DATABASE_URL=postgresql://localhost/build bundle exec rake assets:precompile")
	app["config/database.yml"] = "development:\n"
	assert.NotContains(t, buildRails(write(t, t.TempDir(), app), "gem 'pg'\nsprockets"), "DATABASE_URL")
}

// HU-EJE-02: a server that is only in an optional group of packages is not installed (incubator).
func TestEJE02_ServerOfAnotherGroup(t *testing.T) {
	const project = "[project]\nname = \"x\"\ndependencies = [\n    \"django>=6\",\n]\n\n"
	const group = "[dependency-groups]\ndev = [\"flake8\"]\nprod = [\n    \"gunicorn\",\n]\n\n[tool.black]\nline = 9\n"
	text := installedText(write(t, t.TempDir(), map[string]string{"pyproject.toml": project + group}))
	assert.Contains(t, text, "django")
	assert.NotContains(t, text, "gunicorn")
	assert.Contains(t, text, "line = 9")
}
