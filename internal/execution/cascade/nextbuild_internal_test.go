package cascade

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

// HU-EJE-02: a build of Next.js that needs the database to write its pages only compiles them, once, and keeps what the
// build does before (PhoneCareHub). Another failure, or a script that ends in something else, changes nothing.
func TestEJE02_NextPagesThatNeedTheDatabase(t *testing.T) {
	fix := func(command, script, log string) (string, string) {
		c := recipe.Component{Name: "app", Language: "typescript"}
		if command != "" {
			c.BuildEnv = map[string]string{railpackBuildCmd: command}
		}
		f := &sandbox.Failure{Stage: sandbox.StageBuild, Component: "app", Log: log}
		pkg := nodePackage{Scripts: map[string]string{"build": script}}
		done := fixNode(&c, t.TempDir(), pkg, f)
		return c.BuildEnv[railpackBuildCmd], done
	}
	const failure = `Error occurred prerendering page "/". Read more: https://nextjs.org/docs/messages/prerender-error`
	const compiled = "npm run build -- --experimental-build-mode compile"

	command, done := fix("", "next build", failure)
	assert.Equal(t, compiled, command)
	assert.NotEmpty(t, done)
	command, _ = fix("npx prisma generate && npm run build", "prisma generate && next build --turbopack", failure)
	assert.Equal(t, "npx prisma generate && "+compiled, command)
	_, done = fix(compiled, "next build", failure)
	assert.Empty(t, done, "it did not help")
	command, _ = fix("", "next build && next-sitemap", failure)
	assert.Empty(t, command)
	command, _ = fix("", "next build", "Type error: Property 'x' does not exist")
	assert.Empty(t, command)
}
