package stack

import (
	"encoding/json"
	"path"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/camtordev/bunji/internal/analysis"
)

// components applies the rules to every manifest: each folder keeps the match of highest priority.
func (d *Detector) components(s *scan) []analysis.Component {
	best := map[string]analysis.Component{}
	prio := map[string]int{}
	for _, rel := range s.files {
		if s.isPackage(rel) {
			continue
		}
		for _, r := range d.rules.components {
			c, ok := d.match(s, r, rel)
			if !ok || r.fromCode() {
				continue
			}
			if p, seen := prio[c.Path]; !seen || r.Priority > p {
				best[c.Path], prio[c.Path] = c, r.Priority
			}
			break // rules are sorted by priority: the first match of this file is its best
		}
	}
	if c, ok := d.codeComponent(s); ok && !hasServer(best, c) {
		best[c.Path] = c
	}
	if c, ok := d.plainPHP(s, best); ok {
		best[c.Path] = c
	}
	s.withoutVendored(best)
	out := make([]analysis.Component, 0, len(best))
	for _, c := range best {
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool {
		fi, fj := out[i].Kind == analysis.KindFrontend, out[j].Kind == analysis.KindFrontend
		if fi != fj {
			return fi
		}
		return out[i].Path < out[j].Path
	})
	return out
}

// match reports whether rule r recognizes the manifest rel and builds the component.
func (d *Detector) match(s *scan, r compiled, rel string) (analysis.Component, bool) {
	dir := folder(rel)
	if ok, _ := path.Match(r.Manifest, path.Base(rel)); !ok {
		return analysis.Component{}, false
	}
	if len(r.OnlyIn) > 0 && !slices.Contains(r.OnlyIn, dir) {
		return analysis.Component{}, false
	}
	content := s.code(rel)
	if r.Contains != "" && !strings.Contains(content, r.Contains) {
		return analysis.Component{}, false
	}
	if r.containsRe != nil && !r.containsRe.MatchString(content) {
		return analysis.Component{}, false
	}
	compDir := dir
	if len(r.OnlyIn) > 0 {
		compDir = "." // a static site in public/ is served from the project root
	}
	c := analysis.Component{
		Path: compDir, Language: languageOf(s, r, dir), Framework: r.Framework, Kind: r.Kind, Evidence: rel, Rule: r.ID,
		Variant: variantOf(r, content), PackageManager: packageManager(s, r, dir),
		Version: version(s, r, dir, content), Port: port(s, r, dir),
	}
	if c.Framework == "" {
		c.Framework = analysis.FrameworkUnknown
	}
	return c, true
}

func languageOf(s *scan, r compiled, dir string) string {
	for _, l := range r.langIf {
		if s.has(join(dir, l.File)) {
			return l.Language
		}
	}
	return r.Language
}

func variantOf(r compiled, content string) string {
	for _, v := range r.Variants {
		if strings.Contains(content, v.Contains) {
			return v.Name
		}
	}
	return ""
}

func packageManager(s *scan, r compiled, dir string) string {
	if r.PackageManager != "" {
		return r.PackageManager
	}
	for _, l := range r.lockfiles {
		if s.has(join(dir, l.Lockfile)) {
			return l.Name
		}
	}
	return r.defaultPM
}

func port(s *scan, r compiled, dir string) int {
	if r.PortFrom != nil && r.portRe != nil {
		if m := r.portRe.FindStringSubmatch(s.code(join(dir, r.PortFrom.File))); m != nil {
			if p, err := strconv.Atoi(m[1]); err == nil {
				return p
			}
		}
	}
	return r.Port
}

// version reads the version of the framework from the file the rule names, by JSON path or regular expression.
func version(s *scan, r compiled, dir, manifest string) string {
	if r.Version == nil {
		return ""
	}
	data := s.read(join(dir, r.Version.File))
	if len(data) == 0 {
		data = []byte(manifest)
	}
	for _, p := range r.Version.JSON {
		if v := jsonPath(data, p); v != "" {
			return strings.TrimLeft(v, "^~>=< v")
		}
	}
	for _, re := range r.versionRe {
		if m := re.FindSubmatch(data); m != nil {
			return strings.TrimSpace(string(m[1]))
		}
	}
	return ""
}

// jsonPath reads "section.key" from a JSON object whose section holds string values.
func jsonPath(data []byte, p string) string {
	section, key, ok := strings.Cut(p, ".")
	if !ok {
		return ""
	}
	var doc map[string]json.RawMessage
	if json.Unmarshal(data, &doc) != nil {
		return ""
	}
	var values map[string]any
	if json.Unmarshal(doc[section], &values) != nil {
		return ""
	}
	v, _ := values[key].(string)
	return v
}

func join(dir, file string) string {
	if dir == "." {
		return file
	}
	return dir + "/" + file
}
