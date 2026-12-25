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
