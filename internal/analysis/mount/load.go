package mount

import (
	"context"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"
)

// maxFileBytes is the largest file read; a bigger one is generated or bundled code, not a route file.
const maxFileBytes = 1 << 20

// Languages of a source file.
const (
	langPython = "python"
	langJS     = "javascript"
	langJava   = "java"
)

var (
	skipDirs = []string{".git", "node_modules", "vendor", "target", "build", "dist", "venv", ".venv", "env",
		"__pycache__", "site-packages", "coverage", "public", "static"}
	langByExt = map[string]string{".py": langPython, ".js": langJS, ".mjs": langJS, ".cjs": langJS, ".ts": langJS,
		".java": langJava}
)

// source is the code of a project that can mount routes, by path relative to the root.
type source struct {
	files map[string]*srcFile
	paths []string
}

// srcFile is one file with its comments blanked out, so that a mount in a comment is not read.
type srcFile struct {
	rel  string
	lang string
	text string
	nl   []int
}

func load(ctx context.Context, dir string) (*source, error) {
	src := &source{files: map[string]*srcFile{}}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if cerr := ctx.Err(); cerr != nil {
			return cerr
		}
		if d.IsDir() {
			if p != dir && slices.Contains(skipDirs, d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		lang, ok := langByExt[strings.ToLower(path.Ext(d.Name()))]
		if !ok || !d.Type().IsRegular() {
			return nil
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		if f := readFile(p, filepath.ToSlash(rel), lang); f != nil {
			src.files[f.rel] = f
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	for rel := range src.files {
		src.paths = append(src.paths, rel)
	}
	sort.Strings(src.paths)
	return src, nil
}

func readFile(p, rel, lang string) *srcFile {
	info, err := os.Stat(p)
	if err != nil || info.Size() > maxFileBytes {
		return nil
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return nil
	}
	text := blankJS(string(data))
	if lang == langPython {
		text = blankPython(string(data))
	}
	f := &srcFile{rel: rel, lang: lang, text: text}
	for i, c := range text {
		if c == '\n' {
			f.nl = append(f.nl, i)
		}
	}
	return f
}

// line returns the 1-based line of the byte offset off.
func (f *srcFile) line(off int) int {
	return sort.SearchInts(f.nl, off) + 1
}

// byLang returns the files of lang, in path order.
func (s *source) byLang(lang string) []*srcFile {
	var out []*srcFile
	for _, rel := range s.paths {
		if f := s.files[rel]; f.lang == lang {
			out = append(out, f)
		}
	}
	return out
}

// has reports whether rel is a file of the project.
func (s *source) has(rel string) bool {
	_, ok := s.files[rel]
	return ok
}

// closest returns, among candidates, the file nearest to from: the one that shares the most folders with it,
// then the shortest, then the first by name. It returns "" when there is none.
func closest(from string, candidates []string) string {
	best, bestShared := "", -1
	for _, c := range candidates {
		shared := sharedDirs(from, c)
		better := shared > bestShared ||
			(shared == bestShared && (len(c) < len(best) || (len(c) == len(best) && c < best)))
		if better {
			best, bestShared = c, shared
		}
	}
	return best
}

func sharedDirs(a, b string) int {
	da, db := strings.Split(path.Dir(a), "/"), strings.Split(path.Dir(b), "/")
	n := 0
	for n < len(da) && n < len(db) && da[n] == db[n] {
		n++
	}
	return n
}
