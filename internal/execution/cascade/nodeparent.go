package cascade

import (
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/camtordev/bunji/internal/execution/recipe"
)

// missingPackage matches how Node and the usual bundlers say that a package is not there.
var missingPackage = regexp.MustCompile(`Cannot find (?:package|module) '(@?[\w-][^'\n]*)'|` +
	`Can't resolve '(@?[\w-][^'\n]*)'|failed to resolve import "(@?[\w-][^"\n]*)"|` +
	`Could not resolve "(@?[\w-][^"\n]*)"`)

// packageSpec matches a name and a version that a shell takes as they are.
var packageSpec = regexp.MustCompile(`^@?[\w./-]+@[\w.^~-]+$`)

// installParents installs, once, the packages that the code at dir uses and that only the manifest of a folder above
// has. Node looks for a package also there, so with the whole project in one machine they are found, but each component
// is built alone. All of them go together: the build only names the first one.
func installParents(c *recipe.Component, src, dir string, pkg nodePackage, log string) bool {
	if !missingPackage.MatchString(log) || strings.Contains(c.BuildEnv[railpackBuildCmd], installAlso) {
		return false
	}
	above := packagesAbove(src, dir)
	maps.DeleteFunc(above, func(name, version string) bool {
		_, own := pkg.Dependencies[name]
		_, dev := pkg.DevDependencies[name]
		return own || dev || !packageSpec.MatchString(name+"@"+version)
	})
	var specs []string
	for _, name := range usedPackages(dir, slices.Sorted(maps.Keys(above))) {
		specs = append(specs, name+"@"+above[name])
	}
	if len(specs) == 0 {
		return false
	}
	build := c.BuildEnv[railpackBuildCmd]
	if build == "" && pkg.Scripts["build"] != "" {
		build = "npm run build"
	}
	setVar(&c.BuildEnv, railpackBuildCmd, strings.TrimSuffix(installAlso+strings.Join(specs, " ")+" && "+build, " && "))
	return true
}

// packagesAbove returns the packages of the manifests of the folders above dir, inside src, with the version of the
// nearest one.
func packagesAbove(src, dir string) map[string]string {
	above := map[string]string{}
	for at := filepath.Dir(dir); inside(src, at); at = filepath.Dir(at) {
		parent, _ := readPackage(at) // a folder without a manifest has none
		for _, list := range []map[string]string{parent.Dependencies, parent.DevDependencies} {
			for name, version := range list {
				if _, nearer := above[name]; !nearer {
					above[name] = version
				}
			}
		}
	}
	return above
}

// installAlso installs packages next to the ones of the manifest, without changing it and without the lock file, which
// may be the one that could not be installed before.
const installAlso = "npm install --no-save --no-package-lock --legacy-peer-deps "

// maxForgotten is how many packages that nothing declares are installed: each one costs a build.
const maxForgotten = 6

// installForgotten installs the package that the code asks for and no manifest names: the author had it in the
// computer. The name of the module says which one it is, since Node has no other way to find it.
func installForgotten(c *recipe.Component, pkg nodePackage, log string) bool {
	m := missingPackage.FindStringSubmatch(log)
	if m == nil {
		return false
	}
	parts := strings.Split(m[1]+m[2]+m[3]+m[4], "/")
	name := parts[0]
	if strings.HasPrefix(name, "@") && len(parts) > 1 {
		name += "/" + parts[1]
	}
	build := c.BuildEnv[railpackBuildCmd]
	if !registryName.MatchString(name) || pkg.has(name) || strings.Contains(build+" ", " "+name+" ") ||
		len(strings.Fields(strings.TrimPrefix(before(build), installAlso))) >= maxForgotten {
		return false
	}
	if build == "" && pkg.Scripts["build"] != "" {
		build = "npm run build"
	}
	if rest, ok := strings.CutPrefix(build, installAlso); ok {
		build = installAlso + name + " " + rest // together: npm takes away what another order left without a manifest
	} else {
		build = strings.TrimSuffix(installAlso+name+" && "+build, " && ")
	}
	setVar(&c.BuildEnv, railpackBuildCmd, build)
	return true
}

// before returns the first order of a build when it installs packages, or "".
func before(build string) string {
	if !strings.HasPrefix(build, installAlso) {
		return ""
	}
	first, _, _ := strings.Cut(build, " && ")
	return first
}

// registryName matches the name of a package in the registry; an alias of the project, as @/lib, is not one.
var registryName = regexp.MustCompile(`^(?:@[a-z0-9][\w.-]*/)?[a-z0-9][a-z0-9._-]*$`)

func inside(root, p string) bool {
	rel, err := filepath.Rel(root, p)
	return err == nil && filepath.IsLocal(rel)
}

// usedPackages returns the packages of names that the code at dir imports.
func usedPackages(dir string, names []string) []string {
	used := map[string]bool{}
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil // what cannot be read says nothing
		}
		if d.IsDir() {
			if d.Name() == "node_modules" || d.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		ext := []string{".js", ".jsx", ".ts", ".tsx", ".mjs", ".cjs", ".vue", ".svelte", ".css"}
		if !d.Type().IsRegular() || !slices.Contains(ext, filepath.Ext(p)) {
			return nil
		}
		text, err := os.ReadFile(p)
		if err != nil {
			return nil
		}
		for _, name := range names {
			for _, form := range []string{`"` + name + `"`, `'` + name + `'`, `"` + name + `/`, `'` + name + `/`} {
				used[name] = used[name] || strings.Contains(string(text), form)
			}
		}
		return nil
	})
	return slices.DeleteFunc(names, func(name string) bool { return !used[name] })
}
