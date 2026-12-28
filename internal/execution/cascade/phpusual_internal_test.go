package cascade

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

// HU-EJE-02: an image of PHP has the extensions of any server besides the ones that the project names, and goes back to
// these, once, when it cannot be built. The other languages are not touched.
func TestEJE02_ExtensionsOfAnyServer(t *testing.T) {
	rc := recipe.Recipe{Components: []recipe.Component{{Name: "app", Language: "php",
		BuildEnv: map[string]string{railpackPHPExtensions: "gd,pdo_mysql"}}, {Name: "ui", Language: "javascript"}}}
	retry := era{needed: withUsualExtensions(&rc)}

	assert.Equal(t, "bcmath,exif,gd,intl,pdo_mysql,zip", rc.Components[0].BuildEnv[railpackPHPExtensions])
	assert.Empty(t, rc.Components[1].BuildEnv)

	ctx, build := context.Background(), &sandbox.Failure{Stage: sandbox.StageBuild, Component: "app"}
	assert.False(t, Cascade{}.onlyNeededExtensions(ctx, &rc, &sandbox.Failure{Stage: sandbox.StageStart,
		Component: "app"}, &retry), "a start does not fail for having more")
	assert.True(t, Cascade{}.onlyNeededExtensions(ctx, &rc, build, &retry))
	assert.Equal(t, "gd,pdo_mysql", rc.Components[0].BuildEnv[railpackPHPExtensions])
	assert.False(t, Cascade{}.onlyNeededExtensions(ctx, &rc, build, &retry), "only once")
}
