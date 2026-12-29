package cascade

import (
	"context"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/camtordev/bunji/internal/execution/cascade/pysource"
	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

// noMain matches a server that does not find the module main, where Railpack supposes that every Flask is.
var noMain = regexp.MustCompile(`No module named '?main'?\s*$|No module named '?main'?\n`)

// useFlaskModule starts, once, a Flask application with the module that has it.
func (c Cascade) useFlaskModule(ctx context.Context, src string, rc *recipe.Recipe, f *sandbox.Failure) bool {
	i := slices.IndexFunc(rc.Components, func(x recipe.Component) bool { return x.Name == f.Component })
	if i < 0 || f.Stage != sandbox.StageStart || rc.Components[i].Framework != "flask" || !noMain.MatchString(f.Log) {
		return false
	}
	x := &rc.Components[i]
	app := pysource.Read(filepath.Join(src, filepath.FromSlash(x.Path))).FlaskApp()
	if app == "" || x.BuildEnv[railpackStartCmd] != "" {
		return false
	}
	if !strings.Contains(app, ":") {
		app += ":app"
	}
	c.logger().InfoContext(ctx, "starting the module of the application", "component", x.Name, "module", app)
	setVar(&x.BuildEnv, railpackStartCmd, "gunicorn --bind 0.0.0.0:$PORT "+app)
	return true
}
