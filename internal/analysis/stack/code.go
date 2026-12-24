package stack

import (
	"path"
	"strings"

	"github.com/camtordev/bunji/internal/analysis"
)

// fromCode reports whether the rule recognizes a component from its code and not from a manifest.
func (r compiled) fromCode() bool { return path.Ext(r.Manifest) == ".py" || r.fromPHP() }

// fromPHP reports whether the rule recognizes a component from its PHP pages (see plainPHP).
func (r compiled) fromPHP() bool { return r.Language == "php" && r.PackageManager == "" }

// codeComponent returns the component that the code of a project without manifest shows: the one of the rule of highest
// priority and, among them, the nearest to the root. There is only one, since a second match is a script or an example
// more often than another application.
func (d *Detector) codeComponent(s *scan) (analysis.Component, bool) {
	var best analysis.Component
	priority := 0
	for _, r := range d.rules.components {
		if !r.fromCode() || r.fromPHP() {
			continue
		}
		for _, rel := range s.files {
			nearer := best.Path == "" || r.Priority > priority ||
				r.Priority == priority && depth(rel) < depth(best.Evidence)
			if !nearer {
				continue
			}
			if c, ok := d.match(s, r, rel); ok {
				best, priority = c, r.Priority
			}
		}
	}
	if best.Path == "" {
		return analysis.Component{}, false
	}
	best.Path = s.outOfPackage(best.Path)
	return best, true
}

func depth(rel string) int { return strings.Count(rel, "/") }

// outOfPackage returns the folder that Python runs from to load the code at dir: the first one that is not a package.
func (s *scan) outOfPackage(dir string) string {
	for dir != "." && s.has(join(dir, "__init__.py")) {
		dir = path.Dir(dir)
	}
	return dir
}

// hasServer reports whether some component with a manifest is a server. A package.json next to the code and without a
// known framework only builds its styles.
func hasServer(components map[string]analysis.Component, code analysis.Component) bool {
	for _, c := range components {
		tools := c.Path == code.Path && c.Framework == analysis.FrameworkUnknown &&
			strings.HasSuffix(c.Evidence, "package.json")
		if c.Kind != analysis.KindFrontend && c.Language != "static" && !tools {
			return true
		}
	}
	return false
}
