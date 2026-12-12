package ingest

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// workingFiles lists the files of the current state: tracked plus untracked, without the ones that
// .gitignore excludes (CA-CLI-03.3) and without the excluded .env files (CA-ING-01.2).
func workingFiles(ctx context.Context, repo git) ([]string, error) {
	out, err := repo.output(ctx, "ls-files", "-z", "--cached", "--others", "--exclude-standard", "--deduplicate")
	if err != nil {
		return nil, err
	}
	return keepCopied(splitZ(out)), nil
}

// workingChanges reads the uncommitted changes of the current state with the hash of their content in
// the repository. `git status` runs without optional locks, so it does not refresh the index.
func workingChanges(ctx context.Context, repo git) ([]change, error) {
	out, err := repo.output(ctx, "status", "--porcelain=v1", "-z", "--untracked-files=all", "--no-renames",
		"--ignore-submodules=all")
	if err != nil {
		return nil, err
	}
	var paths []string
	for _, entry := range splitZ(out) {
		if len(entry) > 3 {
			paths = append(paths, entry[3:])
		}
	}
	src, err := os.OpenRoot(repo.repo)
	if err != nil {
		return nil, fmt.Errorf("ingest: open repository: %w", err)
	}
	defer func() { _ = src.Close() }()
	return sumChanges(src, keepCopied(paths))
}

// keepCopied drops excluded files and folder entries (nested repositories) from a path list.
func keepCopied(paths []string) []string {
	kept := paths[:0]
	for _, p := range paths {
		if p != "" && !strings.HasSuffix(p, "/") && !Excluded(p) {
			kept = append(kept, p)
		}
	}
	return kept
}

func splitZ(out []byte) []string {
	var items []string
	for _, item := range bytes.Split(out, []byte{0}) {
		if len(item) > 0 {
			items = append(items, string(item))
		}
	}
	return items
}

// copyWorkingTree copies the files of the current state from the repository into out. A tracked
// file deleted from the work tree is skipped; folders (submodules) are not copied.
func copyWorkingTree(ctx context.Context, repo git, out *os.Root) error {
	files, err := workingFiles(ctx, repo)
	if err != nil {
		return err
	}
	src, err := os.OpenRoot(repo.repo)
	if err != nil {
		return fmt.Errorf("ingest: open repository: %w", err)
	}
	defer func() { _ = src.Close() }()
	for _, f := range files {
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("ingest: copy: %w", err)
		}
		rel := filepath.FromSlash(f)
		if info, err := src.Lstat(rel); err == nil && info.IsDir() {
			err = copySubmodule(ctx, repo, rel, out) // a folder in the index is an initialized submodule
			if err != nil {
				return fmt.Errorf("ingest: copy submodule %s: %w", f, err)
			}
			continue
		}
		if err := copyEntry(src, out, rel); err != nil {
			return fmt.Errorf("ingest: copy %s: %w", f, err)
		}
	}
	return nil
}

func copyEntry(src, out *os.Root, rel string) error {
	info, err := src.Lstat(rel)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("stat: %w", err)
	}
	switch {
	case info.Mode()&fs.ModeSymlink != 0:
		target, err := src.Readlink(rel)
		if err != nil {
			return fmt.Errorf("readlink: %w", err)
		}
		return writeSymlink(out, rel, target)
	case info.Mode().IsRegular():
		in, err := src.Open(rel)
		if err != nil {
			return fmt.Errorf("open: %w", err)
		}
		defer func() { _ = in.Close() }()
		return writeFile(out, rel, in, info.Mode().Perm())
	default:
		return nil
	}
}

// sumChanges hashes the current content of every changed path in root.
func sumChanges(root *os.Root, paths []string) ([]change, error) {
	changes := make([]change, 0, len(paths))
	for _, p := range paths {
		sum, err := contentSum(root, filepath.FromSlash(p))
		if err != nil {
			return nil, fmt.Errorf("ingest: hash %s: %w", p, err)
		}
		changes = append(changes, change{path: p, sum: sum})
	}
	return changes, nil
}

// contentSum returns the hash of a file, of a symbolic link target, "dir" for a folder or "" when the
// path does not exist.
func contentSum(root *os.Root, rel string) (string, error) {
	info, err := root.Lstat(rel)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("stat: %w", err)
	}
	h := sha256.New()
	switch {
	case info.Mode()&fs.ModeSymlink != 0:
		target, err := root.Readlink(rel)
		if err != nil {
			return "", fmt.Errorf("readlink: %w", err)
		}
		_, _ = io.WriteString(h, "link:"+target)
	case info.Mode().IsRegular():
		f, err := root.Open(rel)
		if err != nil {
			return "", fmt.Errorf("open: %w", err)
		}
		_, cerr := io.Copy(h, f)
		if err := errors.Join(cerr, f.Close()); err != nil {
			return "", fmt.Errorf("read: %w", err)
		}
	default:
		return "dir", nil
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// verifyCopy checks that the copy holds the same changed content that the key was computed from; a
// file edited while it was being copied fails with ErrChanged.
func verifyCopy(out *os.Root, changes []change) error {
	for _, c := range changes {
		sum, err := contentSum(out, filepath.FromSlash(c.path))
		if err != nil {
			return fmt.Errorf("ingest: verify %s: %w", c.path, err)
		}
		if sum != c.sum {
			return fmt.Errorf("%w: %s", ErrChanged, c.path)
		}
	}
	return nil
}
