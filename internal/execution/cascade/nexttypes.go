package cascade

import (
	_ "embed"
	"encoding/base64"
	"regexp"
	"strings"

	"github.com/camtordev/bunji/internal/execution/recipe"
)

// typeFailure matches a build of Next.js that only stops for the types of the code.
var typeFailure = regexp.MustCompile(`(?m)\bType error: `)

//go:embed next-relaxed.sh
var nextRelaxed []byte

// buildWithoutTypes builds, once, a project of Next.js that fails the check of its types. Its author runs it with the
// development server, which does not check them: the code works although it does not pass. The configuration is wrapped
// in the copy inside the image; the script goes encoded because Railpack drops the quotes of a command.
func buildWithoutTypes(c *recipe.Component, pkg nodePackage, log string) bool {
	relax := "echo " + base64.StdEncoding.EncodeToString(nextRelaxed) + " | base64 -d | sh && "
	build := c.BuildEnv[railpackBuildCmd]
	if pkg.Dependencies["next"] == "" || !typeFailure.MatchString(log) || strings.Contains(build, relax) {
		return false
	}
	if build == "" {
		build = "npm run build"
	}
	setVar(&c.BuildEnv, railpackBuildCmd, relax+build)
	return true
}
