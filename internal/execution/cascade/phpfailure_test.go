package cascade

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/camtordev/bunji/internal/execution/recipe"
)

// HU-EJE-02: the extensions that Composer asks for are added until it asks for no other one, and only then the failure
// goes on to the repair agent (urlhub has no composer.lock).
func TestEJE02_ExtensionsThatComposerAsksFor(t *testing.T) {
	rc := recipe.Recipe{Components: []recipe.Component{{Name: "app", Language: "php",
		BuildEnv: map[string]string{"RAILPACK_PHP_EXTENSIONS": "gmp,pdo_mysql"}}, {Name: "api", Language: "php"}}}
	const zip = "- laravel/dusk[v8.3.0] require ext-zip * -> it is missing from your system.\n" +
		"run Composer with `--ignore-platform-req=ext-zip --ignore-platform-req=ext-json` to ignore"
	c, ctx := Cascade{}, context.Background()

	assert.True(t, c.completePHP(ctx, &rc, "app", zip))
	assert.Equal(t, "gmp,pdo_mysql,zip", rc.Components[0].BuildEnv["RAILPACK_PHP_EXTENSIONS"])
	assert.False(t, c.completePHP(ctx, &rc, "app", zip), "nothing new")

	const blocked = "these were not loaded, because they are affected by security advisories (\"PKSA-1\")"
	assert.True(t, c.completePHP(ctx, &rc, "app", blocked))
	assert.Equal(t, "1", rc.Components[0].BuildEnv["COMPOSER_NO_SECURITY_BLOCKING"])
	assert.False(t, c.completePHP(ctx, &rc, "app", blocked))
	assert.Empty(t, rc.Components[1].BuildEnv)
}
