package cascade

import (
	"io/fs"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/camtordev/bunji/internal/execution/recipe"
)

// contextPath matches the path under which a Java application serves all its pages.
var contextPath = regexp.MustCompile(`(?m)^\s*(?:server\.(?:servlet\.)?)?` +
	`context-path\s*[:=]\s*["']?(/[\w/-]*\w)["']?\s*$`)

// openUnderPath opens the web component at the path under which it serves its pages, when it is a Java one that says
// so: at the root, that application answers that there is nothing.
func openUnderPath(rc *recipe.Recipe, src string) {
	x, ok := rc.Component(rc.WebName())
	if !ok || x.Language != "java" {
		return
	}
	dir := filepath.Join(src, filepath.FromSlash(x.Path))
	if module := webModule(dir, readFile(dir, "pom.xml")); module != "" {
		dir = filepath.Join(dir, filepath.FromSlash(module))
	}
	settings := filepath.Join(dir, "src", "main", "resources")
	_ = filepath.WalkDir(settings, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasPrefix(d.Name(), "application.") {
			return nil // a file that cannot be read says nothing, and the ones of a profile are for another place
		}
		if m := contextPath.FindStringSubmatch(readFile(p, "")); m != nil {
			rc.Health.Path = m[1]
			return filepath.SkipAll
		}
		return nil
	})
}
