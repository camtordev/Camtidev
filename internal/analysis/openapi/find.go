package openapi

import (
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

var (
	docNames = []string{"openapi", "swagger"}
	docExts  = []string{".json", ".yaml", ".yml"}
	skipDirs = []string{".git", "node_modules", "vendor", "target", "build", "dist"}
)

// find returns the candidate documents of the copy at dir, relative and sorted: openapi.* and swagger.* at the root
// or under docs/, and api-docs.* anywhere.
func find(dir string) ([]string, error) {
	var out []string
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if p != dir && slices.Contains(skipDirs, d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if isCandidate(rel) && d.Type().IsRegular() {
			out = append(out, rel)
		}
		return nil
	})
	slices.Sort(out)
	return out, err
}

func isCandidate(rel string) bool {
	ext := path.Ext(rel)
	if !slices.Contains(docExts, ext) {
		return false
	}
	name := strings.TrimSuffix(path.Base(rel), ext)
	if name == "api-docs" {
		return true
	}
	if !slices.Contains(docNames, name) {
		return false
	}
	d := path.Dir(rel)
	return d == "." || d == "docs" || strings.HasPrefix(d, "docs/")
}

func readFile(dir, rel string) ([]byte, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()
	f, err := root.Open(rel)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	return readAll(f)
}
