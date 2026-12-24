package cascade

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

// ruby configures one component with those files and returns it.
func ruby(t *testing.T, commit time.Time, files map[string]string) recipe.Component {
	t.Helper()
	rc := recipe.Recipe{Components: []recipe.Component{{Name: "app", Path: ".", Language: "ruby"}}}
	configureRuby(&rc, Input{Target: sandbox.Target{SrcDir: write(t, t.TempDir(), files)}, CommitDate: commit})
	return rc.Components[0]
}

const lockEnd = "\nPLATFORMS\n  ruby\n\nBUNDLED WITH\n   1.15.4\n"

// HU-EJE-02: a Ruby project gets the version that it names, else the one of its time that its Rails runs with.
func TestEJE02_RubyOfTheProject(t *testing.T) {
	for name, c := range map[string]struct {
		date  string
		files map[string]string
		want  string
	}{
		"of its day":     {"2022-02-19", map[string]string{"Gemfile": "gem 'sinatra'\n"}, "3.0"},
		"before any":     {"2016-02-19", map[string]string{"Gemfile": "gem 'sinatra'\n"}, "2.5"},
		"no date":        {"", map[string]string{"Gemfile": "gem 'sinatra'\n"}, ""},
		"rails 5":        {"2023-02-19", map[string]string{"Gemfile": "gem 'rails', '~> 5.1.5'\n"}, "2.6"},
		"rails, no date": {"", map[string]string{"Gemfile": "gem 'rails', '~> 6.0.3', '>= 6.0.3.3'\n"}, "2.7"},
		"locked rails": {"2023-02-19", map[string]string{"Gemfile": "gem 'rails'\n",
			"Gemfile.lock": "    rails (6.1.4)\n"}, "3.0"},
		"new rails": {"", map[string]string{"Gemfile": "gem 'rails', '~> 8.0'\n"}, ""},
		"ruby-version": {"2018-02-19", map[string]string{"Gemfile": "gem 'rails', '~> 5.1'\n",
			".ruby-version": "ruby-2.7.2\n"}, ""},
		"exact":      {"2018-02-19", map[string]string{"Gemfile": "ruby '2.6.3'\n"}, ""},
		"range":      {"2018-02-19", map[string]string{"Gemfile": "ruby '~> 2.7.0'\n"}, "2.7"},
		"open range": {"2022-02-19", map[string]string{"Gemfile": "ruby \">= 2.6\"\n"}, "3.0"},
		"locked ruby": {"2018-02-19", map[string]string{"Gemfile": "x\n",
			"Gemfile.lock": "RUBY VERSION\n   ruby 2.7.1p83\n"}, ""},
		"railpack.json": {"2018-02-19", map[string]string{"Gemfile": "x\n", "railpack.json": "{}"}, ""},
	} {
		var commit time.Time
		if c.date != "" {
			commit = day(t, c.date)
		}
		assert.Equal(t, c.want, ruby(t, commit, c.files).BuildEnv["RAILPACK_RUBY_VERSION"], name)
	}
}

// HU-EJE-02: the gems of an older Ruby are compiled as they were then, with the Bundler of their lock file, and the
// build uses the lock file of the installation. A project of today keeps the installation of Railpack.
func TestEJE02_InstallsGems(t *testing.T) {
	const app = "module A\n  class Application < Rails::Application\n"
	c := ruby(t, day(t, "2021-02-19"), map[string]string{"Gemfile": "gem 'rails', '~> 6.0'\ngem 'sqlite3'\n",
		"Gemfile.lock": "    mimemagic (0.3.5)\n    rails (6.0.3)\n" +
			"    puma (3.6.2)\n    sprockets (4.0.0)\n    sqlite3 (1.4.2)" + lockEnd,
		"config/application.rb": app})
	assert.Equal(t, "export PATH=/usr/local/bundle/bin:$PATH && "+permissive+" && gem install -N bundler:1.15.4 && "+
		"bundle lock --conservative --update mimemagic && "+
		"bundle lock --conservative --update puma && bundle install && "+
		"cp Gemfile.lock /usr/local/bundle/Gemfile.lock", c.BuildEnv[railpackInstallCmd])
	assert.Equal(t, "export PATH=/usr/local/bundle/bin:$PATH && "+
		"cp /usr/local/bundle/Gemfile.lock Gemfile.lock && bundle exec rake assets:precompile",
		c.BuildEnv[railpackBuildCmd])
	assert.Contains(t, c.Env["PATH"], "/usr/local/bundle/bin:")
	assert.Equal(t, "... libsqlite3-dev shared-mime-info", c.BuildEnv["RAILPACK_DEPLOY_APT_PACKAGES"])

	c = ruby(t, day(t, "2021-02-19"), map[string]string{"Gemfile": "gem 'rails', '~> 6.0'\ngem 'sprockets'\n",
		"config/application.rb": app, "config/webpacker.yml": "", "yarn.lock": "", "db/migrate/1_a.rb": ""})
	assert.Contains(t, c.BuildEnv[railpackBuildCmd], noYarnCheck+
		" && yarn install --frozen-lockfile --ignore-engines && bundle exec rake assets:precompile")
	assert.Contains(t, c.BuildEnv[railpackStartCmd], noYarnCheck+"; rm -f")

	c = ruby(t, day(t, "2026-02-19"), map[string]string{"Gemfile": "gem 'rails'\n",
		"Gemfile.lock": "    rails (8.0.0)" + lockEnd})
	assert.Equal(t, map[string]string{"RAILPACK_RUBY_VERSION": "3.4"}, c.BuildEnv)
	c = ruby(t, day(t, "2026-02-19"), map[string]string{"Gemfile": "gem 'rails'\n",
		"Gemfile.lock": "    rails (8.0.0)\n\nPLATFORMS\n  arm64-darwin-23\n\nDEPENDENCIES\n"})
	assert.Contains(t, c.BuildEnv[railpackInstallCmd], " && bundle lock --add-platform x86_64-linux && bundle install")
}

// HU-EJE-06: Rails applies its migrations before it starts; without them every page is an error.
func TestEJE06_StartsRails(t *testing.T) {
	files := map[string]string{"Gemfile": "gem 'rails', '~> 5.2'\n", "db/migrate/1_a.rb": "", "bin/rails": "#!ruby\n"}
	const server = "; bundle exec ruby bin/rails server -b 0.0.0.0 -p ${PORT:-3000}"
	assert.Equal(t, "rm -f tmp/pids/server.pid; bundle exec rake db:migrate"+server,
		ruby(t, day(t, "2026-01-01"), map[string]string{"Gemfile": "ruby '3.4.1'\n" + files["Gemfile"],
			"db/migrate/1_a.rb": "", "bin/rails": "#!ruby\n"}).BuildEnv[railpackStartCmd])
	assert.Equal(t, "cp /usr/local/bundle/Gemfile.lock Gemfile.lock; rm -f tmp/pids/server.pid; "+
		"bundle exec rake db:migrate"+server, ruby(t, time.Time{}, files).BuildEnv[railpackStartCmd])
	files["Gemfile"] = "gem 'rails', '~> 7.0'\n"
	delete(files, "bin/rails")
	assert.Contains(t, ruby(t, time.Time{}, files).BuildEnv[railpackStartCmd], "db:prepare; bundle exec rails server")
	delete(files, "db/migrate/1_a.rb")
	assert.NotContains(t, ruby(t, time.Time{}, files).BuildEnv, railpackStartCmd)
}

// HU-EJE-02: what Bundler, the compiler and Rails say without a doubt is corrected without the agent, once.
func TestEJE02_AdjustsRuby(t *testing.T) {
	adjust := func(c recipe.Component, logs ...string) (recipe.Component, int) {
		c.Name, c.Language = "app", "ruby"
		rc, done := recipe.Recipe{Components: []recipe.Component{c}}, 0
		for _, log := range logs {
			f := &sandbox.Failure{Stage: sandbox.StageBuild, Component: "app", Log: log}
			if (Cascade{}).adjustRuby(context.Background(), &rc, f) {
				done++
			}
		}
		return rc.Components[0], done
	}
	const gone = "Could not find nio4r-2.5.4 in any of the sources"
	env := map[string]string{railpackInstallCmd: "a && bundle install && b"}
	c, n := adjust(recipe.Component{BuildEnv: env}, gone, gone)
	assert.Equal(t, "a && bundle lock --conservative --update nio4r && bundle install && b",
		c.BuildEnv[railpackInstallCmd])
	assert.Equal(t, 1, n)
	c, n = adjust(recipe.Component{BuildEnv: map[string]string{railpackInstallCmd: "bundle install"}},
		"Make sure that `gem install ffi -v '1.9.0'` succeeds before bundling.")
	assert.Equal(t, "bundle lock --conservative --update ffi && bundle install", c.BuildEnv[railpackInstallCmd])
	assert.Equal(t, 1, n)
	const old = "x.c:1: error: passing argument [-Wincompatible-pointer-types]"
	c, n = adjust(recipe.Component{}, old, old)
	assert.Contains(t, c.BuildEnv[railpackInstallCmd], "-fpermissive")
	assert.Equal(t, 1, n)
	const logger = "uninitialized constant ActiveSupport::LoggerThreadSafeLevel::Logger (NameError)"
	c, n = adjust(recipe.Component{BuildEnv: map[string]string{railpackBuildCmd: "b"}}, logger, logger)
	assert.Equal(t, "-rlogger", c.Env["RUBYOPT"])
	assert.Equal(t, "export RUBYOPT=-rlogger && b", c.BuildEnv[railpackBuildCmd])
	assert.Equal(t, 1, n)
}
