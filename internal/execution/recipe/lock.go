package recipe

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
)

// dependencyFiles are the manifests and lockfiles whose change invalidates a recipe.
var dependencyFiles = []string{
	"package.json", "package-lock.json", "yarn.lock", "pnpm-lock.yaml", "composer.json", "composer.lock",
	"pom.xml", "build.gradle", "build.gradle.kts", "requirements.txt", "poetry.lock", "pyproject.toml",
	"go.mod", "go.sum", "Gemfile.lock",
}

// skippedDirs are vendored or generated directories, never part of the hash.
var skippedDirs = []string{".git", "node_modules", "vendor", "target", "build", "dist", ".camtidev"}

// LockHash returns the SHA-256 of the dependency files under root, with their relative paths, in
// a stable order.
func LockHash(root string) (string, error) {
	var files []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && path != root && slices.Contains(skippedDirs, d.Name()) {
			return filepath.SkipDir
		}
		if d.Type().IsRegular() && slices.Contains(dependencyFiles, d.Name()) {
			files = append(files, path)
		}
		return nil
	})
	if err != nil {
		return "", fmt.Errorf("recipe: walk %s: %w", root, err)
	}
	slices.Sort(files)
	h := sha256.New()
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			return "", fmt.Errorf("recipe: read %s: %w", f, err)
		}
		rel, err := filepath.Rel(root, f)
		if err != nil {
			return "", fmt.Errorf("recipe: relative path of %s: %w", f, err)
		}
		_, _ = fmt.Fprintf(h, "%s\x00%d\x00", filepath.ToSlash(rel), len(data))
		_, _ = h.Write(data)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
