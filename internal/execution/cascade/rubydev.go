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

var (
	// stoppedAtGem matches the gem that stops the installation.
	stoppedAtGem = regexp.MustCompile(`An error occurred while installing ([a-z0-9][\w-]*) \(`)
	// devGroup matches a group of gems for the author only, with what is in it.
	devGroup = regexp.MustCompile(`(?ms)^group\s+(?::(?:development|test)\s*,?\s*)+do\b(.*?)^end\b`)
)

// withoutDevGem takes out of the Gemfile, in the copy inside the image, a gem that cannot be installed and that the
// project only has for its author to write or test the code: no page of the application uses it (base-app and its
// debugger, which only knows two versions of Ruby).
func (c Cascade) withoutDevGem(ctx context.Context, src string, rc *recipe.Recipe, f *sandbox.Failure) bool {
	i := slices.IndexFunc(rc.Components, func(x recipe.Component) bool { return x.Name == f.Component })
	m := stoppedAtGem.FindStringSubmatch(f.Log)
	if i < 0 || m == nil || f.Stage != sandbox.StageBuild || rc.Components[i].Language != "ruby" {
		return false
	}
	x := &rc.Components[i]
	install := x.BuildEnv[railpackInstallCmd]
	remove := "sed -i /gem.*[^a-z]" + m[1] + "[^a-z-]/d " + gemfile + " && "
	gems := readFile(filepath.Join(src, filepath.FromSlash(x.Path)), gemfile)
	if install == "" || strings.Contains(install, remove) || !onlyForAuthor(gems, m[1]) {
		return false
	}
	c.logger().InfoContext(ctx, "a gem of the author that cannot be installed is left out", "component", x.Name,
		"gem", m[1])
	setVar(&x.BuildEnv, railpackInstallCmd, remove+install)
	if build := x.BuildEnv[railpackBuildCmd]; build != "" {
		setVar(&x.BuildEnv, railpackBuildCmd, remove+build) // the build copies the files of the project again
	}
	return true
}

// onlyForAuthor reports whether a Gemfile names the gem in the groups for the author and nowhere else.
func onlyForAuthor(gems, name string) bool {
	named := regexp.MustCompile(`(?m)^\s*gem\s+['"]` + regexp.QuoteMeta(name) + `['"]`)
	return named.MatchString(gems) && !named.MatchString(devGroup.ReplaceAllString(gems, ""))
}
