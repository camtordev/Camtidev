package cascade

import (
	"context"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/camtordev/bunji/internal/execution/cascade/pysource"
	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

var (
	// missingModule matches a module that is not installed, by its whole name: a missing part of a package means
	// another version, not another package. WTForms has its own message.
	missingModule = regexp.MustCompile(`No module named '?(\w+)'?\s|Install '(\w+)' for email validation support`)
	// limitedTo matches the first installation of pipInstall, with the date of the packages and then what it installs.
	limitedTo = regexp.MustCompile(`&& (env \S+ \S+/uv pip install \S+ \S+ --exclude-newer \S+` +
		`(?: --exclude-newer-package \S+)*) ([^&]*[^& ])`)
)

// addMissing installs the package of a module that a Python component does not find when it starts, once for each: the
// author had it and forgot to write it down, or it was part of another one. Only the packages known by name are.
func (c Cascade) addMissing(ctx context.Context, src string, rc *recipe.Recipe, f *sandbox.Failure) bool {
	if f.Stage != sandbox.StageStart {
		return false
	}
	for i := range rc.Components {
		x := &rc.Components[i]
		if x.Language != "python" || (x.Name != f.Component && f.Component != recipe.GatewayName) {
			continue
		}
		for _, m := range missingModule.FindAllStringSubmatch(f.Log+"\n", -1) {
			name, ok := pysource.PackageOf(m[1] + m[2])
			if !ok || !installToo(x, filepath.Join(src, filepath.FromSlash(x.Path)), name) {
				continue
			}
			c.logger().InfoContext(ctx, "installing a package that no manifest names", "component", x.Name,
				"package", name)
			return true
		}
	}
	return false
}

// installToo adds a package to the installation of c, and reports whether it was not there and could be added.
func installToo(c *recipe.Component, dir, name string) bool {
	command := c.BuildEnv[railpackInstallCmd]
	if command == "" {
		if pythonManifest(dir) != requirementsFile {
			return false // only the tool of the project installs its packages
		}
		command = newVenv + " && " + venvBin + "/pip install -r " + requirementsFile
	}
	add := " && " + venvBin + "/pip install " + name
	if m := limitedTo.FindStringSubmatch(command); m != nil {
		// Again with the others: alone, it changes the version of Django for the one that its last version asks for.
		add = " && " + m[1] + " " + name + " " + m[2]
	}
	if !strings.Contains(command, venvBin) || strings.Contains(command+" ", add+" ") {
		return false
	}
	setInstall(c, command+add)
	return true
}
