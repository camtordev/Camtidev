package cascade

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/camtordev/bunji/internal/execution/recipe"
)

const (
	nodeManifest = "package.json"
	npmLock      = "package-lock.json"
	// railpackNpmInstall replaces the command of npm that installs the packages, and only it: Railpack goes on copying
	// just the manifests before it.
	railpackNpmInstall = "RAILPACK_NODE_NPM_INSTALL"
	// railpackSPA is the folder of the files that a frontend compiles; with it, Railpack serves them.
	railpackSPA = "RAILPACK_SPA_OUTPUT_DIR"
	npmInstall  = "npm install"
)

// nodeOptionsVar and legacyOpenSSL let webpack 4 hash with an algorithm that OpenSSL 3, the one of Node 17 and later,
// turned off.
const (
	nodeOptionsVar = "NODE_OPTIONS"
	legacyOpenSSL  = "--openssl-legacy-provider"
)

// nodePackage is what the cascade reads of a package.json.
type nodePackage struct {
	Main            string            `json:"main"`
	PackageManager  string            `json:"packageManager"`
	Scripts         map[string]string `json:"scripts"`
	Engines         engines           `json:"engines"`
	Dependencies    map[string]string `json:"dependencies"`
	DevDependencies map[string]string `json:"devDependencies"`
}

// engines are the versions that a package asks for. Old packages write a list, which says nothing useful.
type engines map[string]string

// UnmarshalJSON reads the object and ignores any other form.
func (e *engines) UnmarshalJSON(data []byte) error {
	var m map[string]string
	if json.Unmarshal(data, &m) == nil {
		*e = m
	}
	return nil
}

// readPackage reads the package.json of dir, and reports whether there is a valid one.
func readPackage(dir string) (nodePackage, bool) {
	var p nodePackage
	err := json.Unmarshal([]byte(readFile(dir, nodeManifest)), &p)
	return p, err == nil
}

// version returns the version that the package asks of a dependency, or "".
func (p nodePackage) version(name string) string {
	if v := p.Dependencies[name]; v != "" {
		return v
	}
	return p.DevDependencies[name]
}

func (p nodePackage) has(name string) bool { return p.version(name) != "" }

// usesNode reports whether the build of c installs the packages of a package.json: the one of a Ruby project compiles
// its styles and scripts with them, as the one of a PHP project does.
func usesNode(c recipe.Component) bool {
	return slices.Contains([]string{"javascript", "typescript"}, c.Language) || compilesAssets(c)
}

// compilesAssets reports whether c uses Node only in its build, and starts with another program.
func compilesAssets(c recipe.Component) bool { return c.Language == "ruby" || c.Language == "php" }

// configureNode gives the components of Node the version of Node and the packages of their time, and a start command
// that needs only what is installed. The Node of today does not run the tools of years ago: webpack 4 stops with its
// OpenSSL and the native modules do not compile.
func configureNode(rc *recipe.Recipe, in Input) {
	for i := range rc.Components {
		c := &rc.Components[i]
		if !usesNode(*c) {
			continue
		}
		dir := filepath.Join(in.Target.SrcDir, filepath.FromSlash(c.Path))
		pkg, ok := readPackage(dir)
		if !ok || fileExists(filepath.Join(dir, "railpack.json")) {
			continue
		}
		chosen := chooseNode(dir, pkg, in.CommitDate)
		if chosen > 0 {
			setVar(&c.BuildEnv, runtimeVars["node"], version{major: chosen}.majorText())
		}
		if oldBundler(pkg) && (chosen > lastOldOpenSSL || chosen == 0 && !choosesNode(dir, pkg)) {
			setVar(&c.BuildEnv, nodeOptionsVar, legacyOpenSSL)
		}
		if chosen > 0 && packageManager(dir, pkg) == "yarn" {
			setVar(&c.BuildEnv, yarnIgnoreEngines, "true")
		}
		withoutBrowsers(c, pkg)
		var missing []string
		if !compilesAssets(*c) {
			missing = startNode(c, dir, pkg)
		}
		installNode(c, dir, pkg, in.CommitDate, missing)
	}
}

// yarnIgnoreEngines makes Yarn install a package that asks for another version of Node, as npm does.
const yarnIgnoreEngines = "YARN_IGNORE_ENGINES"

// packageManager returns the tool that Railpack installs the packages of dir with.
func packageManager(dir string, pkg nodePackage) string {
	if name, _, _ := strings.Cut(pkg.PackageManager, "@"); name != "" {
		return name
	}
	for _, f := range [][2]string{{"pnpm-lock.yaml", "pnpm"}, {"bun.lockb", "bun"}, {"bun.lock", "bun"},
		{".yarnrc.yml", "yarn"}, {"yarn.lock", "yarn"}} {
		if fileExists(filepath.Join(dir, f[0])) {
			return f[1]
		}
	}
	for _, name := range []string{"pnpm", "bun", "yarn"} {
		if pkg.Engines[name] != "" {
			return name
		}
	}
	return "npm"
}

// installNode changes the installation with npm: without a lock file every version is the last one of the day of the
// last commit, and the tools that the scripts use and no manifest names are added.
func installNode(c *recipe.Component, dir string, pkg nodePackage, commit time.Time, missing []string) {
	if packageManager(dir, pkg) != "npm" {
		return
	}
	command := npmInstall
	if !commit.IsZero() && !hasNpmLock(dir) {
		command += beforeFlag(commit)
	}
	if len(missing) > 0 {
		command = "sh -c '" + command + " && " + command + " --no-save " + strings.Join(missing, " ") + "'"
	}
	if command != npmInstall {
		setVar(&c.BuildEnv, railpackNpmInstall, command)
	}
}

func hasNpmLock(dir string) bool {
	return fileExists(filepath.Join(dir, npmLock)) || fileExists(filepath.Join(dir, "npm-shrinkwrap.json"))
}

// beforeFlag makes npm see only the versions that had come out on the day of the last commit.
func beforeFlag(commit time.Time) string {
	return " --before=" + commit.UTC().AddDate(0, 0, 1).Format(time.DateOnly)
}

// bundlers are the packages that bring webpack 4 or an older one, up to the major version that changed it.
var bundlers = map[string]int{"webpack": 5, "react-scripts": 5, "@vue/cli-service": 5, "@angular/cli": 12,
	"@angular-devkit/build-angular": 12, "@rails/webpacker": 6, "laravel-mix": 6, "next": 11, "nuxt": 3, "gatsby": 3}

// oldBundler reports whether the package compiles its files with webpack 4 or an older one.
func oldBundler(pkg nodePackage) bool {
	for name, changed := range bundlers {
		if m := firstNumber.FindString(pkg.version(name)); m != "" && number(m) < changed {
			return true
		}
	}
	return false
}

// browserDownloads are the packages that download a whole browser when they are installed, and the variable of each one
// that leaves it out. Their applications use it to make a PDF or to test themselves, and all the rest works without
// it: the download is large, comes from a server of its own and stopped the build of Gas-Agency-System.
var browserDownloads = map[string][2]string{
	"puppeteer":        {"PUPPETEER_SKIP_DOWNLOAD", "true"},
	"playwright":       {"PLAYWRIGHT_SKIP_BROWSER_DOWNLOAD", "1"},
	"@playwright/test": {"PLAYWRIGHT_SKIP_BROWSER_DOWNLOAD", "1"},
	"cypress":          {"CYPRESS_INSTALL_BINARY", "0"},
}

// withoutBrowsers builds the component without the browsers that its packages download.
func withoutBrowsers(c *recipe.Component, pkg nodePackage) {
	for name, v := range browserDownloads {
		if pkg.Dependencies[name] != "" || pkg.DevDependencies[name] != "" {
			setVar(&c.BuildEnv, v[0], v[1])
		}
	}
}
