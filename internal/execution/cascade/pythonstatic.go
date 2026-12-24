package cascade

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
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
	if code := pysource.Read(dir); code.ListsStatic() {
		beforeDjango(c, code, dir, djangoCollect)
	}
}

// linkFolders gives the folders beside manage.py the name that the settings write with another case.
func linkFolders(c *recipe.Component, dir string) {
	code := pysource.Read(dir)
	entries, err := os.ReadDir(filepath.Join(dir, filepath.FromSlash(code.ManageDir())))
	if err != nil {
		return
	}
	var folders []string
	for _, e := range entries {
		if e.IsDir() {
			folders = append(folders, e.Name())
		}
	}
	asked := code.AskedFolders(folders)
	for _, folder := range slices.Sorted(maps.Keys(asked)) {
		if safePath.MatchString(folder) {
			beforeDjango(c, code, dir, "ln -sfn "+folder+" "+asked[folder]+"; ")
		}
	}
}

// beforeDjango runs a command before the server starts, in the folder of manage.py.
func beforeDjango(c *recipe.Component, code *pysource.Source, dir, command string) {
	start := c.BuildEnv[railpackStartCmd]
	if start == "" {
		start = djangoStart(code, dir)
	}
	if start == "" {
		return
	}
	if at := strings.Index(start, djangoMigrate); at >= 0 { // after the command has changed to its folder
		start = start[:at] + command + start[at:]
	} else {
		start = command + start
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
