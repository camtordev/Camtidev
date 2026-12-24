package cascade_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/execution/cascade"
	"github.com/camtordev/bunji/internal/execution/executiontest"
)

// HU-EJE-02: an application with Prisma generates its client in the build, before its own build command, unless it
// already does it; any other keeps the build that Railpack finds.
func TestEJE02_PrismaClientIsGeneratedInTheBuild(t *testing.T) {
	const deps = `,"dependencies":{"express":"4","@prisma/client":"5"}}`
	for pkg, want := range map[string]string{
		`{"scripts":{"start":"node a.js"}` + deps:                                        "npx prisma generate",
		`{"scripts":{"start":"node a.js","build":"tsc"}` + deps:                          "npx prisma generate && npm run build",
		`{"scripts":{"start":"node a.js","build":"prisma generate && tsc"}` + deps:       "",
		`{"scripts":{"start":"node a.js","build":"tsc"},"dependencies":{"express":"4"}}`: "",
	} {
		in := input(project(t, map[string]string{"package.json": pkg}))

		res, err := cascade.Cascade{Launcher: &executiontest.Launcher{}}.Run(context.Background(), in)

		require.NoError(t, err)
		assert.Equal(t, want, res.Recipe.Components[0].BuildEnv["RAILPACK_BUILD_CMD"], pkg)
	}
}
