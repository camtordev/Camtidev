package cascade

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/camtordev/bunji/internal/analysis"
)

// runModule starts the jar of the module, and not the ones that only have its classes or its sources.
const runModule = "java $JAVA_OPTS -Dserver.port=$PORT -jar " +
	"$(ls -1 target/*.jar | grep -v -e plain -e sources -e javadoc | head -n 1)"

var (
	pomModules = regexp.MustCompile(`<modules>\s*<module>`)
	// springMain matches the class that starts an application of Spring Boot.
	springMain = regexp.MustCompile(`(?m)^@SpringBootApplication\b`)
	// webPom matches the dependencies of a module that answers on the web, and pagesPom the ones that draw pages.
	webPom   = regexp.MustCompile(`spring-boot-starter-(?:web|webmvc|webflux|tomcat|undertow|jetty)\b`)
	pagesPom = regexp.MustCompile(`spring-boot-starter-(?:thymeleaf|freemarker|mustache)\b|tomcat-embed-jasper`)
	webName  = regexp.MustCompile(`(?i)(?:^|[-_/])(?:web|webapp|app|main|server|admin|portal|ui|site)(?:$|[-_])`)
)

// maxModuleDepth is how deep the modules of a project are looked for.
const maxModuleDepth = 3

// webModule returns the module of a Maven project of several that people open in the browser, relative to dir, or ""
// when the project has no modules or none starts. The root of such a project builds nothing that can be started.
func webModule(dir, pom string) string {
	if !pomModules.MatchString(pom) {
		return ""
	}
	best, bestScore := "", 0
	for _, module := range startableModules(dir) {
		folder := filepath.Join(dir, filepath.FromSlash(module))
		own := readFile(folder, "pom.xml")
		score := 1
		for _, sign := range []struct {
			found  bool
			points int
		}{
			{webPom.MatchString(own), 2}, {pagesPom.MatchString(own), 8}, {webName.MatchString(module), 1},
			{isDir(filepath.Join(folder, "src", "main", "resources", "templates")), 8},
			{isDir(filepath.Join(folder, "src", "main", "resources", "static")), 4},
			{isDir(filepath.Join(folder, "src", "main", "webapp")), 8},
		} {
			if sign.found {
				score += sign.points
			}
		}
		if score > bestScore {
			best, bestScore = module, score
		}
	}
	return best
}

// startableModules returns the modules with a class that starts Spring Boot, sorted.
func startableModules(dir string) []string {
	var found []string
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil // an unreadable folder has no module that could be built
		}
		if d.IsDir() {
			if p != dir && (strings.HasPrefix(d.Name(), ".") || slices.Contains(notModules, d.Name())) {
				return filepath.SkipDir
			}
			return nil
		}
		module := moduleOf(dir, p)
		if module != "" && !slices.Contains(found, module) && springMain.MatchString(readFile(p, "")) {
			found = append(found, module)
		}
		return nil
	})
	return found
}

// withoutModules leaves out the modules of a Maven project of the root that starts one of them: the root builds them
// all, and alone they do not find their parent.
func withoutModules(root string, components []analysis.Component) []analysis.Component {
	i := slices.IndexFunc(components, func(c analysis.Component) bool { return c.Path == "." && c.Language == "java" })
	if i < 0 || webModule(root, readFile(root, "pom.xml")) == "" {
		return components
	}
	return slices.DeleteFunc(slices.Clone(components), func(c analysis.Component) bool {
		return c.Path != "." && c.Language == "java" &&
			fileExists(filepath.Join(root, filepath.FromSlash(c.Path), "pom.xml"))
	})
}

// moduleOf returns the module of the source file p, relative to dir, or "" when it is of the root or of none.
func moduleOf(dir, p string) string {
	root, _, ok := strings.Cut(filepath.ToSlash(p), "/src/main/")
	if !ok || filepath.Ext(p) != ".java" && filepath.Ext(p) != ".kt" {
		return ""
	}
	rel, err := filepath.Rel(dir, filepath.FromSlash(root))
	rel = filepath.ToSlash(rel)
	if err != nil || rel == "." || strings.Count(rel, "/") >= maxModuleDepth || !safePath.MatchString(rel) ||
		!fileExists(filepath.Join(filepath.FromSlash(root), "pom.xml")) {
		return ""
	}
	return rel
}

// notModules are the folders without modules.
var notModules = []string{"node_modules", "target", "test", "docs"}

func isDir(p string) bool {
	info, err := os.Stat(p)
	return err == nil && info.IsDir()
}
