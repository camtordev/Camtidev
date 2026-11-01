package pipeline

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

// hashArtifact returns the hex SHA-256 of a file, or of a directory tree: for each regular file, in lexical
// order, its slash-separated relative path, a NUL byte, the hex hash of its content and a newline.
func hashArtifact(ctx context.Context, path string) (string, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return "", fmt.Errorf("pipeline: stat artifact: %w", err)
	}
	if info.Mode().IsRegular() {
		return hashFile(ctx, path)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("pipeline: artifact %s is neither a file nor a directory", path)
	}
	return hashTree(ctx, path)
}

func hashTree(ctx context.Context, root string) (string, error) {
	h := sha256.New()
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.Type().IsRegular() {
			return nil
		}
		sum, err := hashFile(ctx, p)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return fmt.Errorf("pipeline: relative path: %w", err)
		}
		_, err = fmt.Fprintf(h, "%s\x00%s\n", filepath.ToSlash(rel), sum)
		return err
	})
	if err != nil {
		return "", fmt.Errorf("pipeline: hash tree %s: %w", root, err)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func hashFile(ctx context.Context, path string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", fmt.Errorf("pipeline: hash file: %w", err)
	}
	f, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("pipeline: open artifact: %w", err)
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", fmt.Errorf("pipeline: read artifact %s: %w", path, err)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
