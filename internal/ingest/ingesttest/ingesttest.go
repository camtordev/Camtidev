// Package ingesttest builds local git repositories for the tests of ingest and of the CLI. It needs
// the git binary and never touches the network.
package ingesttest

import (
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// fixedDate makes commit SHAs deterministic.
const fixedDate = "2026-11-01T10:00:00Z"

// Isolate points git at no global or system configuration for the rest of the test, so the dev's
// settings never change the results. It uses t.Setenv: the test cannot run in parallel.
func Isolate(t testing.TB) {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_AUTHOR_NAME", "Camtidev Test")
	t.Setenv("GIT_AUTHOR_EMAIL", "test@camtidev.invalid")
	t.Setenv("GIT_COMMITTER_NAME", "Camtidev Test")
	t.Setenv("GIT_COMMITTER_EMAIL", "test@camtidev.invalid")
	t.Setenv("GIT_AUTHOR_DATE", fixedDate)
	t.Setenv("GIT_COMMITTER_DATE", fixedDate)
}

// Repo is a git repository in a temporary folder.
type Repo struct {
	t testing.TB
	// Dir is the root of the work tree.
	Dir string
}

// NewRepo isolates git and runs `git init` in a new temporary folder.
func NewRepo(t testing.TB) *Repo {
	t.Helper()
	Isolate(t)
	r := &Repo{t: t, Dir: filepath.Join(t.TempDir(), "repo")}
	if err := os.MkdirAll(r.Dir, 0o750); err != nil {
		t.Fatalf("create repo dir: %v", err)
	}
	r.Git("init", "--quiet", "--initial-branch=main")
	return r
}

// Write creates or replaces the slash-separated file rel with content.
func (r *Repo) Write(rel, content string) {
	r.t.Helper()
	path := filepath.Join(r.Dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		r.t.Fatalf("create dir for %s: %v", rel, err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		r.t.Fatalf("write %s: %v", rel, err)
	}
}

// Remove deletes the slash-separated file rel.
func (r *Repo) Remove(rel string) {
	r.t.Helper()
	if err := os.Remove(filepath.Join(r.Dir, filepath.FromSlash(rel))); err != nil {
		r.t.Fatalf("remove %s: %v", rel, err)
	}
}

// Commit stages everything and commits it; it returns the SHA of the new commit.
func (r *Repo) Commit(msg string) string {
	r.t.Helper()
	r.Git("add", "--all")
	r.Git("commit", "--quiet", "--allow-empty", "-m", msg)
	return r.Git("rev-parse", "HEAD")
}

// Git runs git in the repository without optional locks and returns its trimmed output.
func (r *Repo) Git(args ...string) string {
	r.t.Helper()
	cmd := exec.Command("git", append([]string{"-C", r.Dir, "--no-optional-locks"}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		r.t.Fatalf("git %s: %v: %s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

// State is the observable state of the repository: `git status` and the hash of every entry,
// including the .git folder.
type State struct {
	Status string
	Files  map[string]string
}

// State records the status and every file of the repository.
func (r *Repo) State() State {
	r.t.Helper()
	return State{Status: r.Git("status", "--porcelain=v1", "--untracked-files=all"), Files: Tree(r.t, r.Dir)}
}

// Tree returns, for every entry under dir, its type, permissions and content hash.
func Tree(t testing.TB, dir string) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		files[filepath.ToSlash(rel)] = info.Mode().String() + " " + entryHash(p, info)
		return nil
	})
	if err != nil {
		t.Fatalf("walk %s: %v", dir, err)
	}
	return files
}

func entryHash(p string, info fs.FileInfo) string {
	var data []byte
	switch {
	case info.Mode()&fs.ModeSymlink != 0:
		target, _ := os.Readlink(p)
		data = []byte(target)
	case info.Mode().IsRegular():
		data, _ = os.ReadFile(p)
	default:
		return "-"
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
