package cascade

import (
	"strings"

	"github.com/camtordev/bunji/internal/execution/cascade/pysource"
	"github.com/camtordev/bunji/internal/execution/recipe"
)

const (
	djangoMigrate = "python manage.py migrate"
	djangoCollect = "python manage.py collectstatic --noinput; "
)

// collectStatic makes the list of static files before the server starts in the projects of Django whose pages need it:
// their authors make it when they publish them, and without it every page is an error.
func collectStatic(c *recipe.Component, dir string) {
	code := pysource.Read(dir)
	if !code.ListsStatic() {
		return
	}
	start := c.BuildEnv[railpackStartCmd]
	if start == "" {
		start = djangoStart(code, dir)
	}
	if start == "" {
		return
	}
	if at := strings.Index(start, djangoMigrate); at >= 0 { // after the command has changed to its folder
		start = start[:at] + djangoCollect + start[at:]
	} else {
		start = djangoCollect + start
	}
	setVar(&c.BuildEnv, railpackStartCmd, start)
}

// djangoStart is the command with which Railpack starts a project that installs its server, or "".
func djangoStart(code *pysource.Source, dir string) string {
	if web := procfileWeb(dir); web != "" {
		return web
	}
	if app := code.WSGIApplication(); app != "" {
		return djangoMigrate + " --noinput && gunicorn --bind 0.0.0.0:$PORT " + app
	}
	return ""
}
