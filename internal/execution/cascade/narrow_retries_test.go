package cascade

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

// HU-EJE-02: an endless recursion of another application is not the one of the integers: a newer Ruby or Rails does not
// go back to Ruby 2.3, where it cannot run.
func TestEJE02_AnotherEndlessRecursion(t *testing.T) {
	const recursion = "app/models/tree.rb:4:in `up': stack level too deep (SystemStackError)"
	for ruby, log := range map[string]string{"3.2": recursion, "": recursion,
		"2.5": recursion + "\n/bundle/gems/activesupport-6.0.1/lib/active_support/callbacks.rb:1"} {
		c := recipe.Component{BuildEnv: map[string]string{railpackInstallCmd: "bundle install"}}
		if ruby != "" {
			c.BuildEnv[runtimeVars["ruby"]] = ruby
		}
		assert.Empty(t, fixRuby(&c, log), ruby)
		assert.Empty(t, c.BuildEnv[sandbox.RubyImage])
	}
	own := recipe.Component{BuildEnv: map[string]string{railpackInstallCmd: "bundle install"}}
	assert.NotEmpty(t, fixRuby(&own, "stack level too deep\n/gems/activesupport-4.2.1/lib/x.rb:1"))
}

// HU-EJE-02: a command that cannot leave out the scripts is not "changed" again and again.
func TestEJE02_ScriptsOfAnotherCommand(t *testing.T) {
	c := recipe.Component{BuildEnv: map[string]string{railpackNpmInstall: "npm ci"}}
	assert.False(t, withoutScripts(&c))
	assert.Equal(t, "npm ci", c.BuildEnv[railpackNpmInstall])
}

// HU-EJE-02: a package that could work with mysql, as TypeORM and Knex say in their lock entry, does not bring it.
func TestEJE02_OptionalClientOfMySQL(t *testing.T) {
	dir := write(t, t.TempDir(), map[string]string{"package-lock.json": `"node_modules/typeorm": {
		"peerDependenciesMeta": {"mysql": {"optional": true}, "pg": {"optional": true}}}`})
	assert.False(t, bringsOldMySQL(dir, "."))
}
