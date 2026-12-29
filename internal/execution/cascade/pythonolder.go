package cascade

import (
	"context"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

// pythonFrame matches a line of a trace of Python, with its file.
var pythonFrame = regexp.MustCompile(`File "([^"]+)", line \d+`)

// useOlderPython tries, once, the oldest Python that can be installed with an application that stops inside a library:
// each version of Python takes away things that the libraries of before use, and the packages of plain code, as
// eventlet, do not say with which ones they work (ABUAD-LMS).
func (c Cascade) useOlderPython(ctx context.Context, src string, rc *recipe.Recipe, f *sandbox.Failure) bool {
	i := slices.IndexFunc(rc.Components, func(x recipe.Component) bool { return x.Name == f.Component })
	if i < 0 || f.Stage != sandbox.StageStart || rc.Components[i].Language != "python" || answered(*rc, f.Component) {
		return false
	}
	x := &rc.Components[i]
	oldest, now := pythonReleases[0].version, x.BuildEnv[runtimeVars["python"]]
	frames := pythonFrame.FindAllStringSubmatch(f.Log, -1)
	if now == oldest || len(frames) == 0 || !strings.Contains(frames[len(frames)-1][1], "site-packages") ||
		missingModule.MatchString(f.Log+"\n") || choosesPython(filepath.Join(src, filepath.FromSlash(x.Path))) {
		return false
	}
	c.logger().InfoContext(ctx, "a library stops, trying the oldest Python", "component", x.Name, "version", oldest,
		"before", now)
	setVar(&x.BuildEnv, runtimeVars["python"], oldest)
	return true
}
