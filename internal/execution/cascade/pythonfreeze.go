package cascade

import (
	"context"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

// A list written with "pip freeze" is a photo of what the author has installed, with every package and its version. It
// may not agree with what the packages say of each other, because pip only warns about that when it installs them one
// by one, and it refuses the whole list at once (mini-digi).

var (
	// contradiction is what pip or uv say of a list whose versions cannot go together.
	contradiction = regexp.MustCompile(`ResolutionImpossible|No solution found when resolving dependencies`)
	// fromList matches the option that reads the list of packages.
	fromList = regexp.MustCompile(` -r (?:` + regexp.QuoteMeta(linuxRequirements) + `|` +
		regexp.QuoteMeta(requirementsFile) + `)`)
	// pinnedLine matches a line with a fixed version, and listLine any line with a package.
	pinnedLine = regexp.MustCompile(`^[\w.\[\],-]+\s*={2,3}\s*[^\s*]+(?:\s*;.*)?(?:\s+#.*)?$`)
)

const (
	noDeps = " --no-deps"
	// minFrozen is how many packages a list has at least to be a photo of an installation and not a choice.
	minFrozen = 10
)

// asFrozen installs a list like that as it is, without what each package asks for, which is in the list too.
func (c Cascade) asFrozen(ctx context.Context, src string, rc *recipe.Recipe, f *sandbox.Failure) bool {
	if f.Stage != sandbox.StageBuild || !contradiction.MatchString(f.Log) {
		return false
	}
	for i := range rc.Components {
		x := &rc.Components[i]
		dir := filepath.Join(src, filepath.FromSlash(x.Path))
		if x.Name != f.Component || x.Language != "python" || pythonManifest(dir) != requirementsFile {
			continue
		}
		command := x.BuildEnv[railpackInstallCmd]
		if command == "" {
			command = plainInstall
		}
		list := fromList.FindString(command)
		if list == "" || strings.Contains(command, noDeps) || !frozen(readFile(dir, requirementsFile)) {
			return false
		}
		setInstall(x, strings.Replace(command, list, noDeps+list, 1))
		c.logger().InfoContext(ctx, "installing the list of packages as the author has it", "component", x.Name)
		return true
	}
	return false
}

// frozen reports whether every package of a list has a fixed version.
func frozen(list string) bool {
	n := 0
	for line := range strings.Lines(list) {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if !pinnedLine.MatchString(line) {
			return false
		}
		n++
	}
	return n >= minFrozen
}
