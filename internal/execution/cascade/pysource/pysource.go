package pysource

import (
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// Limits of what is read: a project with more is hardly a web application, and its first files already say enough.
const (
	maxFile  = 1 << 20
	maxFiles = 2000
)

// skipped are the folders without code of the application: its tests, its dependencies and the output of its tools.
var skipped = wordSet(
	"node_modules venv env virtualenv site-packages tests test docs build dist migrations static media")

// Source is the Python code of a project, without its tests.
type Source struct {
	files []file
	// names are the modules and packages of the project, wherever they are, without extension.
	names map[string]bool
	// folders are the paths of its folders.
	folders []string
}

// file is a source file.
type file struct {
	// path has slashes and is relative to the project.
	path string
	// code is its content without the comments of a whole line nor the texts between triple quotes.
	code string
	// header is the start of the content as it is.
	header string
}

// maxHeader is the length of a header, enough for the text that a tool writes at the start of a file.
const maxHeader = 1000

// blockText matches the texts between triple quotes, which are the documentation of a module more often than data.
var blockText = regexp.MustCompile(`(?s)""".*?"""|'''.*?'''`)

// commentLine matches a line that only has a comment.
var commentLine = regexp.MustCompile(`(?m)^[ \t]*#.*$`)

// Read reads the Python files of the project at dir, in order: first the ones nearest to its root. What cannot be read
// is left out.
func Read(dir string) *Source {
	s := &Source{names: map[string]bool{}}
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return fs.SkipDir
		}
		return s.visit(dir, p, d)
	})
	slices.SortStableFunc(s.files, func(a, b file) int {
		if n := strings.Count(a.path, "/") - strings.Count(b.path, "/"); n != 0 {
			return n
		}
		return strings.Compare(a.path, b.path)
	})
	return s
}

func (s *Source) visit(dir, p string, d fs.DirEntry) error {
	if d.IsDir() {
		if p == dir {
			return nil
		}
		if skipped[d.Name()] || strings.HasPrefix(d.Name(), ".") {
			return filepath.SkipDir
		}
		rel, _ := filepath.Rel(dir, p)
		s.names[d.Name()] = true
		s.folders = append(s.folders, filepath.ToSlash(rel))
		return nil
	}
	name, ok := strings.CutSuffix(d.Name(), ".py")
	if !ok || !d.Type().IsRegular() || len(s.files) >= maxFiles {
		return nil
	}
	s.names[name] = true
	if name == "tests" || name == "conftest" || name == "setup" || strings.HasPrefix(name, "test_") {
		return nil
	}
	rel, _ := filepath.Rel(dir, p)
	text := readText(p)
	s.files = append(s.files, file{path: filepath.ToSlash(rel), header: text[:min(len(text), maxHeader)],
		code: commentLine.ReplaceAllString(blockText.ReplaceAllString(text, ""), "")})
	return nil
}

func readText(p string) string {
	f, err := os.Open(p)
	if err != nil {
		return ""
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, maxFile))
	if err != nil {
		return ""
	}
	return strings.ReplaceAll(strings.ToValidUTF8(string(data), ""), "\r\n", "\n")
}

// code returns the code of the file at p, or "".
func (s *Source) code(p string) string {
	i := slices.IndexFunc(s.files, func(f file) bool { return f.path == p })
	if i < 0 {
		return ""
	}
	return s.files[i].code
}

// in returns the files right in the folder dir ("." for the root).
func (s *Source) in(dir string) []file {
	var out []file
	for _, f := range s.files {
		if path.Dir(f.path) == dir {
			out = append(out, f)
		}
	}
	return out
}

// mentions reports whether some file matches re.
func (s *Source) mentions(re *regexp.Regexp) bool {
	return slices.ContainsFunc(s.files, func(f file) bool { return re.MatchString(f.code) })
}
