package cascade

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

func TestEJE02_TablesOfPrismaBeforeTheServer(t *testing.T) {
	dir := files(t, map[string]string{"package.json": `{"scripts":{"start":"next start"}}`,
		"prisma/schema.prisma": "", "prisma/migrations/1/migration.sql": ""})
	pkg, ok := readPackage(dir)
	require.True(t, ok)
	c := recipe.Component{}
	const log = "Error querying the database: Error code 14: Unable to open the database file"
	assert.True(t, createTablesFirst(&c, dir, pkg, log))
	assert.Equal(t, prismaMigrate+" && npm run start", c.BuildEnv[railpackStartCmd])
	assert.False(t, createTablesFirst(&c, dir, pkg, log), "only once")
}

func TestEJE02_NextWithErrorsOfStyle(t *testing.T) {
	pkg := nodePackage{Dependencies: map[string]string{"next": "14"}}
	c := recipe.Component{}
	assert.False(t, buildWithoutLint(&c, pkg, "./app/page.tsx:3:5\nType error: Cannot find name 'x'."))
	const log = "98:62  Error: `'` can be escaped with `&apos;`.  react/no-unescaped-entities\n"
	assert.True(t, buildWithoutLint(&c, pkg, log))
	assert.Equal(t, withoutLint+"npm run build", c.BuildEnv[railpackBuildCmd])
	assert.False(t, buildWithoutLint(&c, pkg, log), "only once")
}

func TestEJE02_NextWithErrorsOfTypes(t *testing.T) {
	pkg := nodePackage{Dependencies: map[string]string{"next": "14"}}
	c := recipe.Component{BuildEnv: map[string]string{railpackBuildCmd: withoutLint + "npm run build"}}
	const log = "38.21 Type error: Route \"app/api/auth/route.ts\" does not match the required types\n"
	assert.True(t, buildWithoutTypes(&c, pkg, log))
	assert.Regexp(t, `^echo \S+ \| base64 -d \| sh && rm -f .* && npm run build$`, c.BuildEnv[railpackBuildCmd])
	assert.False(t, buildWithoutTypes(&c, pkg, log), "only once")
}

func TestEJE02_MavenThatRefusesThePom(t *testing.T) {
	rc := recipe.Recipe{Components: []recipe.Component{{Name: "app", Language: "java"}}}
	f := &sandbox.Failure{Stage: sandbox.StageBuild, Component: "app",
		Log: "[ERROR] [ERROR] Some problems were encountered while processing the POMs:"}
	assert.True(t, Cascade{}.adjustJava(t.Context(), &rc, f))
	assert.Equal(t, usualMaven, rc.Components[0].BuildEnv[railpackPackages])
	assert.False(t, Cascade{}.adjustJava(t.Context(), &rc, f), "only once")
}

func TestEJE02_PagesInSeveralFolders(t *testing.T) {
	const page = "<?php $c = mysqli_connect('localhost', 'root', '', 'shop'); ?><form>"
	got := servedBy(t, "", map[string]string{"admin/login.php": page, "user/login.php": page})
	assert.Equal(t, "admin/login.php", got[sandbox.PHPHome])
	assert.Empty(t, got[sandbox.PHPRoot], "the whole project is served")
	got = servedBy(t, "", map[string]string{"public/index.php": page, "admin/login.php": page})
	assert.Empty(t, got[sandbox.PHPHome])

	got = servedBy(t, "", map[string]string{"Old/index.php": "<?php mysql_connect('localhost');",
		"Updated/index.php": page})
	assert.Equal(t, "5.6", got[sandbox.PHPApache], "the version is the one of the first page")
}

func TestEJE02_GemThatOnlyTheAuthorUses(t *testing.T) {
	src := files(t, map[string]string{
		"Gemfile": "gem 'rails'\ngroup :test, :development do\n  gem \"debugger\"\nend\n"})
	rc := recipe.Recipe{Components: []recipe.Component{{Name: "app", Path: ".", Language: "ruby",
		BuildEnv: map[string]string{railpackInstallCmd: "bundle install"}}}}
	failure := func(gem string) *sandbox.Failure {
		return &sandbox.Failure{Stage: sandbox.StageBuild, Component: "app",
			Log: "An error occurred while installing " + gem + " (1.6.8), and Bundler cannot continue."}
	}
	assert.False(t, Cascade{}.withoutDevGem(t.Context(), src, &rc, failure("rails")))
	assert.True(t, Cascade{}.withoutDevGem(t.Context(), src, &rc, failure("debugger")))
	assert.Equal(t, "sed -i /gem.*[^a-z]debugger[^a-z-]/d Gemfile && bundle install",
		rc.Components[0].BuildEnv[railpackInstallCmd])
	assert.False(t, Cascade{}.withoutDevGem(t.Context(), src, &rc, failure("debugger")), "only once")
}

func TestEJE02_FlaskThatIsNotInMain(t *testing.T) {
	src := files(t, map[string]string{"app.py": "from flask import Flask\napp = Flask(__name__)\n"})
	rc := recipe.Recipe{Components: []recipe.Component{{Name: "app", Path: ".", Language: "python",
		Framework: "flask"}}}
	f := &sandbox.Failure{Stage: sandbox.StageStart, Component: "app",
		Log: "ModuleNotFoundError: No module named 'main'"}
	assert.True(t, Cascade{}.useFlaskModule(t.Context(), src, &rc, f))
	assert.Equal(t, "gunicorn --bind 0.0.0.0:$PORT app:app", rc.Components[0].BuildEnv[railpackStartCmd])
	assert.False(t, Cascade{}.useFlaskModule(t.Context(), src, &rc, f), "only once")
}

func TestEJE02_ServerWhoseBuildNobodyTried(t *testing.T) {
	pkg := nodePackage{Scripts: map[string]string{"dev": "tsx watch src/server.ts", "build": "tsc"},
		Dependencies: map[string]string{"@prisma/client": "6"}}
	c := recipe.Component{Language: "typescript", Framework: "express"}
	assert.False(t, startAsAuthor(&c, pkg, `process "npm install" did not complete successfully`))
	const log = `process "sh -c npx prisma generate && npm run build" did not complete successfully: exit code: 2`
	assert.True(t, startAsAuthor(&c, pkg, log))
	assert.Equal(t, map[string]string{railpackBuildCmd: "npx prisma generate", railpackStartCmd: devStart}, c.BuildEnv)
	assert.False(t, startAsAuthor(&c, pkg, log), "only once")
}

func TestEJE02_LibraryThatWantsAnOlderPython(t *testing.T) {
	rc := recipe.Recipe{Components: []recipe.Component{{Name: "app", Path: ".", Language: "python"}}}
	f := &sandbox.Failure{Stage: sandbox.StageStart, Component: "app", Log: `File "/app/app.py", line 3, in <module>
  File "/app/.venv/lib/python3.10/site-packages/eventlet/timeout.py", line 166, in wrap
TypeError: cannot set 'is_timeout' attribute of immutable type 'TimeoutError'`}
	assert.True(t, Cascade{}.useOlderPython(t.Context(), t.TempDir(), &rc, f))
	assert.Equal(t, "3.9", rc.Components[0].BuildEnv[runtimeVars["python"]])
	assert.False(t, Cascade{}.useOlderPython(t.Context(), t.TempDir(), &rc, f), "only once")
}
