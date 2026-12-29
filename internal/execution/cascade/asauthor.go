package cascade

import (
	"regexp"

	"github.com/camtordev/bunji/internal/execution/recipe"
)

// failedScript matches a build that stops in the script of the project, and not while its packages are installed.
var failedScript = regexp.MustCompile(`process "[^\n]*(?:npm|pnpm|yarn|bun) (?:run )?build[^\n]*" did not complete`)

// startAsAuthor runs a server whose code cannot be built the way in which its author runs it every day, with the
// script dev: a project that is not published yet may have a build that nobody has ever tried (lms). It is the last
// change that is tried, since that server is slower. A frontend without a server has nothing to run so.
func startAsAuthor(c *recipe.Component, pkg nodePackage, log string) bool {
	if pkg.Scripts["dev"] == "" || !failedScript.MatchString(log) || compilesAssets(*c) ||
		isFrontend(Component{Framework: c.Framework, Language: c.Language}) && pkg.Dependencies["next"] == "" ||
		c.BuildEnv[railpackStartCmd] == devStart {
		return false
	}
	build := "true"
	if pkg.has("@prisma/client") {
		build = "npx prisma generate"
	}
	setVar(&c.BuildEnv, railpackBuildCmd, build)
	setVar(&c.BuildEnv, railpackStartCmd, devStart)
	return true
}

const devStart = "npm run dev"
