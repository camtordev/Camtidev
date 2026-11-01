// Package materialize copies a project into an isolated directory and computes its analysis key.
//
// Throwaway P1 code: nothing here moves to the product without going through a story.
package materialize

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// ToolVersion is part of the analysis key.
const ToolVersion = "p1-0.1.0"

// ErrNotGit is returned when the source is not a git repository.
var ErrNotGit = errors.New("source is not a git repository")

// Source identifies what to materialize.
type Source struct {
	// URL of a remote repository; empty for a local path.
	URL string
	// Path of a local repository; ignored when URL is set.
	Path string
	// Ref is a commit, branch or tag. Empty means the current working state (local only).
	Ref string
}

// Result describes the isolated copy.
type Result struct {
	Dir          string `json:"dir"`
	SHA          string `json:"sha"`
	Ref          string `json:"ref"`
	Key          string `json:"key"`
	Reproducible bool   `json:"reproducible"`
}

// Materialize copies the source into workRoot/<key>/src and returns its identity.
// The source repository is never modified: commits are read with git archive.
func Materialize(ctx context.Context, src Source, workRoot string, configHash string) (Result, error) {
	repo, origin, err := resolveRepo(ctx, src, workRoot)
	if err != nil {
		return Result{}, err
	}
	res := Result{Ref: src.Ref, Reproducible: src.Ref != ""}
	var files []byte
	if src.Ref == "" {
		res.SHA, err = git(ctx, repo, "rev-parse", "HEAD")
		if err == nil {
			files, err = workingStateHash(ctx, repo)
		}
	} else {
		res.SHA, err = git(ctx, repo, "rev-parse", src.Ref+"^{commit}")
	}
	if err != nil {
		return Result{}, err
	}
	res.Key = analysisKey(origin, res.SHA, configHash, files)
	res.Dir = filepath.Join(workRoot, res.Key, "src")
	if err := os.RemoveAll(res.Dir); err != nil {
		return Result{}, fmt.Errorf("clean copy dir: %w", err)
	}
	if src.Ref == "" {
		err = copyWorkingState(ctx, repo, res.Dir)
	} else {
		err = extractCommit(ctx, repo, res.SHA, res.Dir)
	}
	return res, err
}

func resolveRepo(ctx context.Context, src Source, workRoot string) (repo, origin string, err error) {
	if src.URL == "" {
		abs, err := filepath.Abs(src.Path)
		if err != nil {
			return "", "", fmt.Errorf("resolve path: %w", err)
		}
		if _, err := git(ctx, abs, "rev-parse", "--git-dir"); err != nil {
			return "", "", fmt.Errorf("%s: %w", abs, ErrNotGit)
		}
		return abs, abs, nil
	}
	if src.Ref == "" {
		return "", "", errors.New("a remote source needs a commit, branch or tag")
	}
	sum := sha256.Sum256([]byte(strings.ToLower(strings.TrimSuffix(src.URL, ".git"))))
	cache := filepath.Join(workRoot, "repos", hex.EncodeToString(sum[:8]))
	if _, statErr := os.Stat(filepath.Join(cache, "HEAD")); statErr != nil {
		if _, err := git(ctx, "", "clone", "--bare", "--filter=blob:none", src.URL, cache); err != nil {
			return "", "", err
		}
	} else if _, err := git(ctx, cache, "fetch", "--tags", "origin"); err != nil {
		return "", "", err
	}
	return cache, src.URL, nil
}

func analysisKey(origin, sha, configHash string, dirty []byte) string {
	h := sha256.New()
	for _, part := range []string{origin, sha, ToolVersion, configHash} {
		h.Write([]byte(part))
		h.Write([]byte{0})
	}
	h.Write(dirty)
	return hex.EncodeToString(h.Sum(nil))[:16]
}

// excluded reports whether a path must not reach the copy (secrets).
func excluded(rel string) bool {
	base := filepath.Base(rel)
	return (base == ".env" || strings.HasPrefix(base, ".env.")) && base != ".env.example"
}

func extractCommit(ctx context.Context, repo, sha, dst string) error {
	cmd := exec.CommandContext(ctx, "git", "-C", repo, "archive", "--format=tar", sha)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("git archive: %w", err)
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("git archive: %w", err)
	}
	if err := untar(out, dst); err != nil {
		_ = cmd.Wait()
		return err
	}
	if err := cmd.Wait(); err != nil {
		return fmt.Errorf("git archive: %w: %s", err, stderr.String())
	}
	return nil
}

func untar(r io.Reader, dst string) error {
	tr := tar.NewReader(r)
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("read archive: %w", err)
		}
		if excluded(hdr.Name) || !filepath.IsLocal(hdr.Name) {
			continue
		}
		target := filepath.Join(dst, hdr.Name)
		switch hdr.Typeflag {
		case tar.TypeDir:
			err = os.MkdirAll(target, 0o755)
		case tar.TypeReg:
			err = writeFile(target, tr, os.FileMode(hdr.Mode)&0o777)
		case tar.TypeSymlink:
			err = os.Symlink(hdr.Linkname, target)
		}
		if err != nil {
			return fmt.Errorf("extract %s: %w", hdr.Name, err)
		}
	}
}

func writeFile(target string, r io.Reader, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode|0o200)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, r); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

func listWorkingFiles(ctx context.Context, repo string) ([]string, error) {
	out, err := git(ctx, repo, "ls-files", "-z", "--cached", "--others", "--exclude-standard")
	if err != nil {
		return nil, err
	}
	var files []string
	for _, f := range strings.Split(out, "\x00") {
		if f != "" && !excluded(f) {
			files = append(files, f)
		}
	}
	return files, nil
}

func workingStateHash(ctx context.Context, repo string) ([]byte, error) {
	files, err := listWorkingFiles(ctx, repo)
	if err != nil {
		return nil, err
	}
	h := sha256.New()
	for _, f := range files {
		data, err := os.ReadFile(filepath.Join(repo, f))
		if err != nil {
			continue // deleted but still tracked
		}
		h.Write([]byte(f))
		h.Write(data)
	}
	return h.Sum(nil), nil
}

func copyWorkingState(ctx context.Context, repo, dst string) error {
	files, err := listWorkingFiles(ctx, repo)
	if err != nil {
		return err
	}
	for _, f := range files {
		in, err := os.Open(filepath.Join(repo, f))
		if err != nil {
			continue
		}
		info, _ := in.Stat()
		err = writeFile(filepath.Join(dst, f), in, info.Mode().Perm())
		_ = in.Close()
		if err != nil {
			return fmt.Errorf("copy %s: %w", f, err)
		}
	}
	return nil
}

func git(ctx context.Context, dir string, args ...string) (string, error) {
	if dir != "" {
		args = append([]string{"-C", dir}, args...)
	}
	cmd := exec.CommandContext(ctx, "git", args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return strings.TrimSpace(string(out)), nil
}
