package codemap

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// maxSource is the biggest file that is read; bigger ones are generated or data.
const maxSource = 1 << 20

// maxLine is the mean length of the lines of a file that a person wrote; a minified one has much longer lines.
const maxLine = 400

// file is a source file. Text has the comments replaced by spaces, so every offset and line stays the same.
type file struct{ path, ext, text string }

type tree struct {
	files   map[string]*file
	paths   []string
	skipped int
	py      map[string][]*pyDef
	where   map[string]string // where are the places of the messages already looked for.
	// gate is the place of a middleware of Next that does not say what it closes screen by screen.
	gate  string
	funcs map[string][]string // funcs are the functions of the code by name, once somebody asks for them.
	conf  map[string]string   // conf are the constants of the settings of Python.
}

var skipDirs = map[string]bool{"node_modules": true, "vendor": true, "dist": true, "build": true, "target": true,
	"venv": true, "env": true, "site-packages": true, "__pycache__": true, "coverage": true, "tmp": true,
	"bower_components": true,
	"test":             true, "tests": true, "spec": true, "__tests__": true, "e2e": true, "cypress": true,

	"storage": true, "static": true, "assets_build": true, "docs": true, "examples": true}

var sourceExts = map[string]bool{".py": true, ".php": true, ".js": true, ".jsx": true, ".ts": true, ".tsx": true,
	".mjs": true, ".cjs": true, ".vue": true, ".svelte": true, ".astro": true, ".java": true, ".kt": true,
	".rb": true, ".go": true,
	".html": true, ".ejs": true, ".pug": true, ".hbs": true, ".handlebars": true, ".erb": true, ".haml": true,
	".slim": true,
	".ftl":  true, ".ftlh": true, ".jsp": true, ".twig": true, ".sql": true, ".prisma": true, ".njk": true,
	".j2": true, ".jinja2": true}

func load(root string) (*tree, error) {
	t := &tree{files: map[string]*file{}}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if p != root && (skipDirs[d.Name()] || strings.HasPrefix(d.Name(), ".")) {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() || !sourceExts[path.Ext(d.Name())] {
			return nil
		}
		return t.add(root, p, d)
	})
	if err != nil {
		return nil, fmt.Errorf("codemap: read %s: %w", root, err)
	}
	slices.Sort(t.paths)
	t.pyIndex()
	return t, nil
}

var testFile = regexp.MustCompile(
	`(^test_.*\.py|_test\.(py|go|rb)|\.(test|spec|stories|min)\.\w+|Tests?\.(java|php|kt))$`)

// testCode matches what a test has inside, whatever the language.
var testCode = regexp.MustCompile(`(?m)^\s*(?:import|from)\s+(?:pytest|unittest|django\.test)|` +
	`^\s*(?:async\s+)?def\s+test_|` +
	`\bfunc Test[A-Z]|\b(?:describe|it|test)\s*\(\s*['"\x60]|@Test\b|extends\s+\w*TestCase|` +
	`<\s*\w*(?:Test|TestCase)\b|` +
	`^\s*package\s+\w+_test\b`)

// isTestFile reports whether a file is a test. Its name is not enough: test_cases.py can be the screens of the cases.
func isTestFile(name, text string) bool {
	if !testFile.MatchString(name) {
		return false
	}
	return !strings.HasPrefix(name, "test_") || testCode.MatchString(text)
}

func (t *tree) add(root, p string, d fs.DirEntry) error {
	info, err := d.Info()
	if err != nil {
		return err
	}
	if info.Size() > maxSource {
		t.skipped++
		return nil
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return err
	}
	if len(data)/(1+bytes.Count(data, []byte("\n"))) > maxLine {
		t.skipped++
		return nil
	}
	if isTestFile(d.Name(), string(data)) {
		return nil
	}
	rel, err := filepath.Rel(root, p)
	if err != nil {
		return err
	}
	rel = filepath.ToSlash(rel)
	if strings.HasSuffix(rel, ".py") && strings.Contains("/"+rel, "/migrations/") {
		return nil // The models say the same, and better.
	}
	ext, text := path.Ext(rel), string(data)
	if indented[ext] {
		text, ext = asERB(text, ext), ".erb"
	}
	t.files[rel] = &file{path: rel, ext: ext, text: blank(text, ext)}
	t.paths = append(t.paths, rel)
	return nil
}

// with returns the files with one of the extensions, in order.
func (t *tree) with(exts ...string) []*file {
	var out []*file
	for _, p := range t.paths {
		if slices.Contains(exts, t.files[p].ext) {
			out = append(out, t.files[p])
		}
	}
	return out
}

// find returns the file whose path is name or ends in it, the one closest to near first.
func (t *tree) find(near string, names ...string) *file {
	for _, n := range names {
		if f := t.files[n]; f != nil {
			return f
		}
		var best *file
		score := -1
		for _, p := range t.paths {
			if strings.HasSuffix(p, "/"+n) {
				if s := common(p, near); s > score || (s == score && strings.Count(p, "/") < strings.Count(best.path,
					"/")) {
					best, score = t.files[p], s
				}
			}
		}
		if best != nil {
			return best
		}
	}
	return nil
}

// common counts the folders that two paths share.
func common(a, b string) int {
	x, y, n := strings.Split(a, "/"), strings.Split(b, "/"), 0
	for n < len(x) && n < len(y) && x[n] == y[n] {
		n++
	}
	return n
}

func (f *file) ref(off int) string {
	return f.path + ":" + strconv.Itoa(1+strings.Count(f.text[:min(off, len(f.text))], "\n"))
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return strconv.Itoa(n) + " " + many
}
