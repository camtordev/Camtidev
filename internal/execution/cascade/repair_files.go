package cascade

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// writeRecipeFile writes content under the work directory of the run, never outside it (CA-EJE-03.3).
func writeRecipeFile(workDir, rel, content string) error {
	clean, err := cleanRecipePath(rel)
	if err != nil {
		return err
	}
	if len(content) > MaxRecipeFileBytes {
		return reject("file %q larger than %d bytes", rel, MaxRecipeFileBytes)
	}
	if workDir == "" {
		return reject("no work directory to write %q", rel)
	}
	if err := os.MkdirAll(workDir, 0o750); err != nil {
		return fmt.Errorf("cascade: work directory: %w", err)
	}
	root, err := os.OpenRoot(workDir)
	if err != nil {
		return fmt.Errorf("cascade: open work directory: %w", err)
	}
	defer func() { _ = root.Close() }()
	if dir := filepath.Dir(clean); dir != "." {
		if err := root.MkdirAll(dir, 0o750); err != nil {
			return reject("cannot create %q: %v", dir, err)
		}
	}
	if err := root.WriteFile(clean, []byte(content), 0o600); err != nil {
		return reject("cannot write %q: %v", rel, err)
	}
	return nil
}

// treeHash is the hash of the names and contents of every file under dir, to prove the source did not change.
func treeHash(dir string) (string, error) {
	var names []string
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			names = append(names, p)
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	sort.Strings(names)
	h := sha256.New()
	for _, n := range names {
		data, err := os.ReadFile(n)
		if err != nil {
			return "", err
		}
		rel, _ := filepath.Rel(dir, n)
		h.Write([]byte(strings.ReplaceAll(rel, `\`, "/") + "\x00" + strconv.Itoa(len(data)) + "\x00"))
		h.Write(data)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
