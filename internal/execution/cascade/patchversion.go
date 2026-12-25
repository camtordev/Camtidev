package cascade

import (
	"context"
	"regexp"
	"slices"

	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

// notInstalled matches the version of a language that the build could not install, with all its numbers.
var notInstalled = regexp.MustCompile(`mise ERROR Failed to install \S*?\b(python|node)@(\d+\.\d+)\.\d+\b`)

// anotherPatch asks for another release of the same minor version, once, when the exact one that the project names
// cannot be installed: its compiled files were withdrawn, or the check of where they come from does not answer
// (DigiTechHealth). The releases of a minor version only fix errors, and the check itself is never turned off.
func (c Cascade) anotherPatch(ctx context.Context, rc *recipe.Recipe, f *sandbox.Failure) bool {
	i := slices.IndexFunc(rc.Components, func(x recipe.Component) bool { return x.Name == f.Component })
	m := notInstalled.FindStringSubmatch(f.Log)
	if i < 0 || m == nil {
		return false
	}
	x, name := &rc.Components[i], versionVars[m[1]]
	if x.BuildEnv[name] == m[2] {
		return false
	}
	setVar(&x.BuildEnv, name, m[2])
	c.logger().InfoContext(ctx, "the exact version cannot be installed, trying another release of it",
		"component", x.Name, "language", m[1], "version", m[2])
	return true
}
