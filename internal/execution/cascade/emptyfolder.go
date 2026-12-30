package cascade

import (
	"context"
	"regexp"
	"slices"
	"strings"

	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

// noFolder matches a folder of the application that a plan of Railpack copies and that is not there.
var noFolder = regexp.MustCompile(`"/app/([\w-]+)": not found`)

// makeFolder creates, in the image, a folder that the plan supposes in every project of its kind: Git keeps no empty
// folders, so one that the author has may not come (kuro-wiki and its lib).
func (c Cascade) makeFolder(ctx context.Context, rc *recipe.Recipe, f *sandbox.Failure) bool {
	i := slices.IndexFunc(rc.Components, func(x recipe.Component) bool { return x.Name == f.Component })
	m := noFolder.FindStringSubmatch(f.Log)
	if i < 0 || m == nil || f.Stage != sandbox.StageBuild {
		return false
	}
	x := &rc.Components[i]
	build := x.BuildEnv[railpackBuildCmd]
	order := "mkdir -p " + m[1]
	if build == "" || strings.HasPrefix(build, order) {
		return false // without an order of its own, the one of Railpack would be lost
	}
	c.logger().InfoContext(ctx, "creating a folder that the repository could not keep", "component", x.Name,
		"folder", m[1])
	setVar(&x.BuildEnv, railpackBuildCmd, order+" && "+build)
	return true
}
