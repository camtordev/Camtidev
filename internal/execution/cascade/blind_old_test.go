package cascade

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

// HU-EJE-02: with the oldest Python, a package fixed to a version that it cannot compile gets the first one that has
// compiled files; the other fixed versions stay (tech-blog).
func TestEJE02_FirstCompiledVersions(t *testing.T) {
	const packages = "django==2.2.28\npandas==1.0.0\nnumpy==1.19.5\nscipy==1.5\npsycopg2-binary==2.8.4\n"

	assert.Equal(t, []string{"pandas==1.1.3", "scipy==1.5.4"}, uncompiled(packages))
	assert.Equal(t, " && echo pandas==1.1.3 > "+overridesFile+" && export UV_OVERRIDE="+overridesFile,
		overrides("pandas==1.0.0\n", true))
	assert.Empty(t, overrides("pandas==1.0.0\n", false))
}

// HU-EJE-02: a native module of the styles of a PHP project that no Node here can build does not stop the system, but
// one of a Node application does (crud_application).
func TestEJE02_StylesWithoutNativeModules(t *testing.T) {
	const failed = "npm ERR! Failed at the node-sass@3.13.1 postinstall script."
	src := write(t, t.TempDir(), map[string]string{"package.json": "{}"})
	install := func(language string) (string, bool) {
		rc := recipe.Recipe{Components: []recipe.Component{{Name: "app", Path: ".", Language: language,
			BuildEnv: map[string]string{railpackNpmInstall: "npm install --before=2017-02-24"}}}}
		f := &sandbox.Failure{Stage: sandbox.StageBuild, Component: "app", Log: failed}
		first := (Cascade{}).adjustNode(context.Background(), src, &rc, f)
		assert.False(t, (Cascade{}).adjustNode(context.Background(), src, &rc, f), "only once")
		return rc.Components[0].BuildEnv[railpackNpmInstall], first
	}

	command, changed := install("php")
	assert.True(t, changed)
	assert.Equal(t, "npm install --ignore-scripts --before=2017-02-24", command)
	_, changed = install("javascript")
	assert.False(t, changed)
}

// HU-EJE-02: a Ruby that brings no Bundler gets one that its Rails accepts, also when the lock file names none
// (todo-rails-angular).
func TestEJE02_BundlerOfAnOldRuby(t *testing.T) {
	rails4, rails5 := "    rails (4.1.4)\n", "    rails (5.0.1)\n"
	assert.Equal(t, "1.17.3", bundlerOf(version{2, 5}, "", rails4))
	assert.Equal(t, "2.3.27", bundlerOf(version{2, 5}, "", rails5))
	assert.Empty(t, bundlerOf(version{2, 7}, "", rails5))
	assert.Equal(t, "1.15.4", bundlerOf(version{2, 5}, "", rails4+"\nBUNDLED WITH\n   1.15.4\n"))
}

// HU-EJE-02: the old client of MySQL counts also when only another package brings it (wde-online-shop).
func TestEJE02_OldClientOfAnotherPackage(t *testing.T) {
	for lock, want := range map[string]bool{
		`"dependencies": {"mysql": {"version": "2.18.1"}}`:                      true,
		`"packages": {"node_modules/mysql": {"version": "2.18.1"}}`:             true,
		`"packages": {"node_modules/knex": {"peerDependencies":{"mysql":"*"}}}`: false,
		`"packages": {"node_modules/mysql2": {"version": "2.3.3"}}`:             false,
	} {
		dir := write(t, t.TempDir(), map[string]string{"api/package-lock.json": lock})
		assert.Equal(t, want, bringsOldMySQL(dir, "api"), lock)
	}
	assert.True(t, bringsOldMySQL(write(t, t.TempDir(), map[string]string{"yarn.lock": "mysql@^2.18.1:\n"}), "."))
}

// HU-EJE-02: an application that sets the mode that MySQL 8 took out gets the version before, once (crud_application).
func TestEJE02_MySQLOfItsTime(t *testing.T) {
	db, _ := sandbox.DatabaseService("mysql")
	rc := recipe.Recipe{Services: []recipe.Service{{Name: "mail"}, sandbox.WithOldClients(db)}}
	const log = "1231 Variable 'sql_mode' can't be set to the value of 'NO_AUTO_CREATE_USER'"

	assert.False(t, Cascade{}.useOlderDatabase(context.Background(), &rc, "another failure"))
	assert.True(t, Cascade{}.useOlderDatabase(context.Background(), &rc, log))
	assert.Contains(t, rc.Services[1].Image, "mysql:5.7@sha256:")
	assert.Equal(t, db.Command, rc.Services[1].Command, "it does not know the options of the passwords")
	assert.False(t, Cascade{}.useOlderDatabase(context.Background(), &rc, log))
}

// HU-EJE-02: a package that the manifest forgot is chosen together with the ones that it fixes, and Bundler cuts its
// message in lines (tech-blog, todo-rails-angular).
func TestEJE02_AddsWithTheOthers(t *testing.T) {
	const install = "env CFLAGS=-fpermissive /app/.venv/bin/uv pip install --python p --exclude-newer 2022-07-26"
	c := recipe.Component{BuildEnv: map[string]string{railpackInstallCmd: "x && " + install + " -r requirements.txt"}}
	assert.True(t, installToo(&c, "", "django-extensions"))
	assert.True(t, installToo(&c, "", "requests"))
	assert.False(t, installToo(&c, "", "requests"))
	assert.Equal(t, "x && "+install+" -r requirements.txt && "+install+" django-extensions -r requirements.txt && "+
		install+" requests -r requirements.txt", c.BuildEnv[railpackInstallCmd])

	m := lostGem.FindStringSubmatch("#27 24.27 Make sure that `gem install json -v '1.8.1' --source 'https://x/'`\n" +
		"#27 24.27 succeeds before bundling.")
	assert.NotNil(t, m)
	assert.Contains(t, m, "json")
}

// HU-EJE-02: a Rails that runs with no Ruby since 2.4 gets the image of the one before, at once when its version says
// it and after the failure when only its last number would (todo-rails-angular).
func TestEJE02_RubyBeforeTheIntegers(t *testing.T) {
	files := map[string]string{"Gemfile": "ruby '2.1.2'\ngem 'rails', '4.1.4'\n",
		"Gemfile.lock": "    rails (4.1.4)" + lockEnd}
	c := ruby(t, day(t, "2016-02-19"), files)
	assert.Equal(t, "2.3", c.BuildEnv[sandbox.RubyImage])
	assert.Equal(t, "2.5", c.BuildEnv["RAILPACK_RUBY_VERSION"])
	assert.Contains(t, c.BuildEnv[railpackInstallCmd], withoutRubyLine+" && export PATH=")
	assert.Contains(t, c.BuildEnv[railpackBuildCmd], withoutRubyLine+" && export PATH=")

	files = map[string]string{"Gemfile": "gem 'rails', '4.2.1'\n", "Gemfile.lock": "    rails (4.2.1)" + lockEnd}
	c = ruby(t, day(t, "2016-02-19"), files)
	assert.Empty(t, c.BuildEnv[sandbox.RubyImage])
	const log = "SystemStackError: stack level too deep"
	assert.Equal(t, "the Ruby of its time", fixRuby(&c, log))
	assert.Equal(t, "2.3", c.BuildEnv[sandbox.RubyImage])
	assert.Empty(t, fixRuby(&c, log), "once")
}

// HU-EJE-02: a Laravel before 5.5 runs on PHP 7.1, since the ones after count nothing with an error in every query
// (crud_application).
func TestEJE02_PHPOfTheFirstLaravel(t *testing.T) {
	for asked, want := range map[string]version{"5.3.*": php71, "5.4.*": php71, "5.5.*": php74, "^6.0": php74} {
		dir := write(t, t.TempDir(), map[string]string{
			"composer.json": `{"require":{"laravel/framework":"` + asked + `"}}`})
		v, ok := laravelPHP(dir, []string{">=5.6.4"})
		assert.True(t, ok)
		assert.Equal(t, want, v, asked)
	}
	assert.Equal(t, firstLaravel8, laravelMajor(t.TempDir()))
}

// HU-EJE-02: the same for the clients of PostgreSQL before its version 10 (todo-rails-angular).
func TestEJE02_PostgresOfItsTime(t *testing.T) {
	db, _ := sandbox.DatabaseService("postgresql")
	rc := recipe.Recipe{Services: []recipe.Service{db}}
	const log = "PG::ConnectionBad: SCRAM authentication requires libpq version 10 or above"

	assert.True(t, Cascade{}.useOlderDatabase(context.Background(), &rc, log))
	assert.Contains(t, rc.Services[0].Image, "postgres:11-alpine@sha256:")
	assert.False(t, Cascade{}.useOlderDatabase(context.Background(), &rc, log), "once")
}
