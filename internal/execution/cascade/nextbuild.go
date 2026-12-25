package cascade

import (
	"cmp"
	"regexp"
	"strings"

	"github.com/camtordev/bunji/internal/execution/recipe"
)

// Next.js writes some pages while it builds, and the ones that read the database need the system to be there already
// (PhoneCareHub). It can also only compile, and then each page is written when somebody asks for it.

const (
	runBuild    = "npm run build"
	compileOnly = " -- --experimental-build-mode compile"
)

var (
	// prerenderFailure is what Next.js says when it could not write a page or read what it needs for it.
	prerenderFailure = regexp.MustCompile(`Error occurred prerendering page|` +
		`Export encountered (?:an error|errors) on|Failed to collect page data`)
	// endsInNext matches a script whose last command is the build of Next.js, which gets the options of the script.
	endsInNext = regexp.MustCompile(`\bnext build\b[^&|;]*$`)
)

// compileNext leaves the pages of Next.js for when the system is running, and reports whether it changed the build.
func compileNext(c *recipe.Component, pkg nodePackage) bool {
	command := cmp.Or(c.BuildEnv[railpackBuildCmd], runBuild)
	if !endsInNext.MatchString(pkg.Scripts["build"]) || !strings.Contains(command, runBuild) ||
		strings.Contains(command, compileOnly) {
		return false
	}
	setVar(&c.BuildEnv, railpackBuildCmd, strings.Replace(command, runBuild, runBuild+compileOnly, 1))
	return true
}
