package stack

import (
	"encoding/json"
	"path"
	"slices"
	"strings"

	"github.com/camtordev/bunji/internal/analysis"
)

// assetDirs are the folders whose files a server gives to the browser as they are: a manifest there is of a library
// that the author copied, unless it is a frontend with its own scripts.
var assetDirs = []string{"static", "public", "assets", "wwwroot", "webroot", "webapp", "vendors", "third_party",
	"third-party"}

// outputDirs are the folders where an IDE leaves its copy of the project.
var outputDirs = []string{"bin", "out"}

// buildManifests are the files that show that a folder of outputDirs repeats the project around it.
var buildManifests = []string{"pom.xml", "build.gradle", "build.gradle.kts", "package.json", "composer.json"}

// withoutCopies removes from the scan the folders that are a copy of the project around them, such as the bin/ of
// Eclipse: neither its components nor its databases are of the application.
func (s *scan) withoutCopies() {
	var copies []string
	for _, rel := range s.files {
		dir := folder(rel)
		if slices.Contains(outputDirs, path.Base(dir)) && slices.Contains(buildManifests, path.Base(rel)) &&
			s.has(join(path.Dir(dir), path.Base(rel))) {
			copies = append(copies, dir)
		}
	}
	s.files = slices.DeleteFunc(s.files, func(rel string) bool {
		return slices.ContainsFunc(copies, func(dir string) bool { return inside(dir, rel) })
	})
}

// withoutVendored removes the components that are a library inside the files of a server.
func (s *scan) withoutVendored(components map[string]analysis.Component) {
	for dir, c := range components {
		for _, server := range components {
			if server.Path != dir && server.Kind == analysis.KindBackend && inside(server.Path, dir) &&
				servesAsAsset(server, dir) && !s.isFrontendApp(c) {
				delete(components, dir)
				break
			}
		}
	}
}

// servesAsAsset reports whether the server gives the folder dir to the browser. A PHP project without framework gives
// all of its folders.
func servesAsAsset(server analysis.Component, dir string) bool {
	if server.Language == "php" && server.Framework == analysis.FrameworkUnknown {
		return true
	}
	rel := strings.TrimPrefix(dir, server.Path+"/")
	return slices.ContainsFunc(strings.Split(rel, "/"), func(name string) bool {
		return slices.Contains(assetDirs, name)
	})
}

// isFrontendApp reports whether the component is a frontend that the project builds, and not the sources of a library
// that supports the same framework: those say what others import from them.
func (s *scan) isFrontendApp(c analysis.Component) bool {
	if c.Kind != analysis.KindFrontend || path.Base(c.Evidence) != "package.json" {
		return false
	}
	var pkg struct {
		Private bool              `json:"private"`
		Scripts map[string]string `json:"scripts"`
		Main    any               `json:"main"`
		Module  any               `json:"module"`
		Files   any               `json:"files"`
		Peers   map[string]any    `json:"peerDependencies"`
	}
	if json.Unmarshal(s.read(c.Evidence), &pkg) != nil {
		return false
	}
	library := pkg.Main != nil || pkg.Module != nil || pkg.Files != nil || len(pkg.Peers) > 0
	if library && !pkg.Private {
		return false
	}
	return slices.ContainsFunc([]string{"start", "dev", "serve", "build"}, func(name string) bool {
		return pkg.Scripts[name] != ""
	})
}

// isPackage reports whether a manifest under the root says itself that it is not of an application: Composer has a type
// for each package, and only the one of an application is project. The authors who do not use Composer copy the
// libraries whole, with their manifest (dompdf in E-Commerce-Website-Using-PHP).
func (s *scan) isPackage(rel string) bool {
	if path.Base(rel) != "composer.json" || folder(rel) == "." {
		return false
	}
	var pkg struct {
		Type string `json:"type"`
	}
	return json.Unmarshal(s.read(rel), &pkg) == nil && pkg.Type != "" && pkg.Type != "project"
}
