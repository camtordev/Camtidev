package cascade

import (
	"context"
	"path"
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
	// pipList matches an installation of a requirements file with the pip of the virtual environment, with its options.
	pipList = regexp.MustCompile(`((?:\benv \S+=\S* )?` + regexp.QuoteMeta(venvBin) +
		`/pip install(?: --\S+)*) -r (\S+)`)
	// fixedVersion matches a requirement whose version is fixed or limited from above, which pip may not raise.
	fixedVersion = regexp.MustCompile(`(?m)^\s*[A-Za-z0-9][\w.\[\],-]*\s*(?:===?|~=|<=?|!=)`)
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
			if !ok && c.installModule(ctx, rc, src, x.Name, m[1]+m[2]) {
				return true
			}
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
	} else if together := withList(command, dir); together != "" {
		add = " && " + together + " " + name // E-82, the same with pip
	}
	if !strings.Contains(command, venvBin) || strings.Contains(command+" ", add+" ") {
		return false
	}
	setInstall(c, command+add)
	return true
}

// withList returns the last installation of a requirements file in command, when that file fixes some version: the
// package is installed with the list, so that pip chooses a release of it that keeps those versions. A list that fixes
// nothing has nothing to keep, and the package goes alone.
func withList(command, dir string) string {
	all := pipList.FindAllStringSubmatch(command, -1)
	if len(all) == 0 {
		return ""
	}
	m := all[len(all)-1]
	if !fixesVersions(dir, m[2]) {
		return ""
	}
	return m[1] + " -r " + m[2]
}

// fixesVersions reports whether a requirements file, or one that it includes, fixes or limits a version.
func fixesVersions(dir, list string) bool {
	name := path.Clean(strings.TrimPrefix(list, appFolder+"/"))
	text := readFile(dir, filepath.FromSlash(name))
	if fixedVersion.MatchString(text) {
		return true
	}
	for _, m := range includedFile.FindAllStringSubmatch(text, -1) {
		included := path.Join(path.Dir(name), m[1])
		if fixedVersion.MatchString(readFile(dir, filepath.FromSlash(included))) {
			return true
		}
	}
	return false
}
