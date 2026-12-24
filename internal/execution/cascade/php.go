package cascade

import (
	"cmp"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

const (
	// railpackPackages fixes the version of a tool; Railpack ignores RAILPACK_PHP_VERSION when composer.json names one.
	railpackPackages = "RAILPACK_PACKAGES"
	// railpackPHPExtensions are the extensions added to the ones that Railpack finds in composer.json.
	railpackPHPExtensions = "RAILPACK_PHP_EXTENSIONS"
)

// phpVersions are the versions with an image, the oldest first.
var phpVersions = []version{{8, 2}, {8, 3}, {8, 4}, {8, 5}}

// builtInPHP are the extensions that every image has.
var builtInPHP = []string{"ctype", "date", "fileinfo", "filter", "hash", "iconv", "json", "libxml", "openssl", "pcre",
	"phar", "reflection", "session", "simplexml", "spl", "standard", "tokenizer", "xmlreader", "xmlwriter"}

// composerPackage is what composer.json and each package of composer.lock require.
type composerPackage struct {
	Name    string            `json:"name"`
	Require map[string]string `json:"require"`
	// RequireDev counts only in composer.json: the one of a package is not installed.
	RequireDev map[string]string `json:"require-dev"`
}

// debugBars are the packages that put a bar of the developer over every page. It is not part of the system.
var debugBars = []string{"barryvdh/laravel-debugbar", "fruitcake/laravel-debugbar"}

// hasDebugBar reports whether the project, whose composer.json is the first of packages, installs one.
func hasDebugBar(packages []composerPackage) bool {
	own := packages[0]
	return slices.ContainsFunc(debugBars, func(name string) bool {
		return own.Require[name] != "" || own.RequireDev[name] != "" ||
			slices.ContainsFunc(packages, func(p composerPackage) bool { return p.Name == name })
	})
}

// configurePHP sets, for the build of the PHP components, the version and the extensions that the locked packages
// need. Railpack reads only composer.json: a package that asked for PHP 8.3 or for zip stopped the build, and without
// the driver of the sandbox database every page failed.
func configurePHP(rc *recipe.Recipe, src string) {
	for i := range rc.Components {
		c := &rc.Components[i]
		if c.Language != "php" {
			continue
		}
		packages := composerPackages(filepath.Join(src, filepath.FromSlash(c.Path)))
		constraints, extensions := phpNeeds(packages)
		if hasDebugBar(packages) {
			setVar(&c.Env, "DEBUGBAR_ENABLED", "false")
		}
		if driver := databaseDriver(*rc); driver != "" && !slices.Contains(extensions, driver) {
			extensions = append(extensions, driver)
		}
		if len(extensions) > 0 {
			slices.Sort(extensions)
			setVar(&c.BuildEnv, railpackPHPExtensions, strings.Join(extensions, ","))
		}
		if len(constraints) > 0 {
			setPHPVersion(c, constraints, packages[0].Require["php"])
		}
	}
}

// setPHPVersion chooses the version that every package allows. When the locked ones are older than every image
// (laragigs), the project itself decides and its packages are resolved again, within the limits of composer.json:
// ignoring what they ask for installs releases that do fail with a newer PHP.
func setPHPVersion(c *recipe.Component, constraints []string, own string) {
	v, ok := phpVersionFor(constraints)
	if !ok {
		setVar(&c.BuildEnv, sandbox.ComposerUpdate, "1")
		if v, ok = phpVersionFor([]string{cmp.Or(own, "*")}); !ok {
			setVar(&c.BuildEnv, "COMPOSER_IGNORE_PLATFORM_REQS", "1")
		}
	}
	setVar(&c.BuildEnv, railpackPackages, "php@"+v.String())
}

// phpNeeds returns the constraints on the version of PHP of the project and its packages, and the extensions that they
// need and the image does not have.
func phpNeeds(packages []composerPackage) (constraints, extensions []string) {
	for _, p := range packages {
		for name, constraint := range p.Require {
			ext, ok := strings.CutPrefix(name, "ext-")
			switch {
			case name == "php":
				constraints = append(constraints, constraint)
			case ok && !slices.Contains(builtInPHP, ext) && !slices.Contains(extensions, ext):
				extensions = append(extensions, ext)
			}
		}
	}
	return constraints, extensions
}

// composerPackages reads what composer.json, the first one, and the packages of composer.lock require; a missing file
// requires nothing.
func composerPackages(dir string) []composerPackage {
	var own composerPackage
	var lock struct {
		Packages    []composerPackage `json:"packages"`
		PackagesDev []composerPackage `json:"packages-dev"`
	}
	for name, into := range map[string]any{"composer.json": &own, "composer.lock": &lock} {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil || json.Unmarshal(data, into) != nil {
			continue
		}
	}
	return append(append([]composerPackage{own}, lock.Packages...), lock.PackagesDev...)
}

func databaseDriver(rc recipe.Recipe) string {
	for _, s := range rc.Services {
		switch s.Engine {
		case sandbox.EnginePostgres:
			return "pdo_pgsql"
		case sandbox.EngineMySQL:
			return "pdo_mysql"
		}
	}
	return ""
}

// phpVersionFor returns the oldest version with an image that every constraint allows; when there is none, the oldest
// one and false.
func phpVersionFor(constraints []string) (version, bool) {
	for _, v := range phpVersions {
		if !slices.ContainsFunc(constraints, func(c string) bool { return !v.satisfies(c) }) {
			return v, true
		}
	}
	return phpVersions[0], false
}
