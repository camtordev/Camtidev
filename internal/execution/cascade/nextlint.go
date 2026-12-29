package cascade

import (
	"regexp"
	"strings"

	"github.com/camtordev/bunji/internal/execution/recipe"
)

// lintFailure matches an error of ESLint, with its place and its rule:
// "98:62  Error: ...  react/no-unescaped-entities".
var lintFailure = regexp.MustCompile(`(?m)\b\d+:\d+\s+Error: .*\s(?:@?[\w-]+/)+[\w-]+\s*$`)

// withoutLint takes away the configuration of ESLint, in the copy inside the image: Next.js before 16 does not build
// a project whose style breaks a rule, and does not look at the style when nothing configures it. The rules say
// nothing of whether the application works.
const withoutLint = "rm -f .eslintrc .eslintrc.* eslint.config.* && "

// buildWithoutLint builds, once, a project of Next.js that only fails for its style.
func buildWithoutLint(c *recipe.Component, pkg nodePackage, log string) bool {
	build := c.BuildEnv[railpackBuildCmd]
	if pkg.Dependencies["next"] == "" || !lintFailure.MatchString(log) || strings.Contains(build, withoutLint) {
		return false
	}
	if build == "" {
		build = "npm run build"
	}
	setVar(&c.BuildEnv, railpackBuildCmd, withoutLint+build)
	return true
}
