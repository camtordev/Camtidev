package ingest

import (
	"bytes"
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// needs reports what a commit requires beyond `git archive`: submodules and files under Git LFS (HU-ING-02).
type needs struct {
	submodules bool
	lfs        bool
}

// any reports whether the commit cannot be copied with `git archive` alone.
func (n needs) any() bool { return n.submodules || n.lfs }

// commitNeeds looks for .gitmodules and for a filter=lfs line in the .gitattributes files of the commit.
func commitNeeds(ctx context.Context, repo git, sha string) (needs, error) {
	out, err := repo.output(ctx, "ls-tree", "-r", "--name-only", "-z", sha)
	if err != nil {
		return needs{}, err
	}
	var n needs
	for _, p := range splitZ(out) {
		switch {
		case p == ".gitmodules":
			n.submodules = true
		case p == ".gitattributes" || strings.HasSuffix(p, "/.gitattributes"):
			content, err := repo.output(ctx, "show", sha+":"+p)
			if err != nil {
				return needs{}, err
			}
			n.lfs = n.lfs || lfsFilter.Match(content)
		}
	}
	return n, nil
}

// checkoutCommit builds a full checkout of sha in dir, with submodules at their referenced commits and
// the real content of the LFS files. It clones the repository of the dev with --shared and never writes
// to it (CA-ING-01.1). Git runs the submodule clones from local paths, which Git blocks by default: the
// file protocol is allowed only for these commands.
func checkoutCommit(ctx context.Context, repo git, sha, dir string, n needs) error {
	if n.lfs {
		if err := checkLFS(ctx, repo); err != nil {
			return err
		}
	}
	if err := cloneNoCheckout(ctx, repo, dir); err != nil {
		return err
	}
	clone := git{bin: repo.bin, repo: dir}
	if origin, err := repo.line(ctx, "remote", "get-url", "origin"); err == nil && origin != "" {
		// A fetch of a remote repository: its submodules and LFS files come from the real remote.
		if _, err := clone.output(ctx, "remote", "set-url", "origin", origin); err != nil {
			return err
		}
	}
	if _, err := clone.output(ctx, "checkout", "--detach", sha); err != nil {
		return err
	}
	if n.submodules {
		if _, err := clone.output(ctx, "-c", "protocol.file.allow=always", "submodule", "update", "--init",
			"--recursive"); err != nil {
			return err
		}
		if err := verifySubmodules(ctx, clone); err != nil {
			return err
		}
	}
	if n.lfs {
		// The clone has no LFS configuration of its own: install it for this clone only, without smudging
		// during checkout, and let `lfs pull` download and place the real files.
		if _, err := clone.output(ctx, "lfs", "install", "--local", "--skip-smudge"); err != nil {
			return err
		}
		if _, err := clone.output(ctx, "lfs", "pull"); err != nil {
			return err
		}
	}
	return nil
}

func cloneNoCheckout(ctx context.Context, repo git, dir string) error {
	cmd := git{bin: repo.bin, repo: filepath.Dir(dir)}
	_, err := cmd.output(ctx, "clone", "--quiet", "--no-checkout", "--shared", repo.repo, dir)
	return err
}

// verifySubmodules checks that every submodule is at the commit the superproject references: `git
// submodule status` marks one that is not with "+", "-" or "U".
func verifySubmodules(ctx context.Context, clone git) error {
	out, err := clone.output(ctx, "submodule", "status", "--recursive")
	if err != nil {
		return err
	}
	for _, line := range bytes.Split(out, []byte{'\n'}) {
		if len(line) > 0 && line[0] != ' ' {
			return fmt.Errorf("%w: submodule not at its referenced commit: %s", ErrGit, strings.TrimSpace(string(line)))
		}
	}
	return nil
}

// copyCheckout copies the files of a checkout into out without .git entries and excluded .env files.
func copyCheckout(ctx context.Context, dir string, out *os.Root) error {
	src, err := os.OpenRoot(dir)
	if err != nil {
		return fmt.Errorf("ingest: open checkout: %w", err)
	}
	defer func() { _ = src.Close() }()
	return fs.WalkDir(src.FS(), ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return fmt.Errorf("ingest: walk checkout: %w", err)
		}
		if cerr := ctx.Err(); cerr != nil {
			return fmt.Errorf("ingest: copy: %w", cerr)
		}
		if p == "." {
			return nil
		}
		if d.Name() == ".git" || Excluded(p) {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return out.MkdirAll(filepath.FromSlash(p), 0o755)
		}
		if err := copyEntry(src, out, filepath.FromSlash(p)); err != nil {
			return fmt.Errorf("ingest: copy %s: %w", p, err)
		}
		return nil
	})
}

// copySubmodule copies the files of the initialized submodule at rel in the current state, with the same
// rules as the superproject: ignored files and .env files stay out (HU-ING-02, current state).
func copySubmodule(ctx context.Context, repo git, rel string, out *os.Root) error {
	sub := git{bin: repo.bin, repo: filepath.Join(repo.repo, rel)}
	if _, err := os.Lstat(filepath.Join(sub.repo, ".git")); err != nil {
		return nil // not initialized: nothing to copy
	}
	files, err := workingFiles(ctx, sub)
	if err != nil {
		return err
	}
	src, err := os.OpenRoot(sub.repo)
	if err != nil {
		return fmt.Errorf("open submodule: %w", err)
	}
	defer func() { _ = src.Close() }()
	if err := out.MkdirAll(rel, 0o755); err != nil {
		return fmt.Errorf("create submodule folder: %w", err)
	}
	dst, err := out.OpenRoot(rel)
	if err != nil {
		return fmt.Errorf("open submodule copy: %w", err)
	}
	defer func() { _ = dst.Close() }()
	for _, f := range files {
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("copy: %w", err)
		}
		if Excluded(filepath.ToSlash(filepath.Join(rel, f))) {
			continue
		}
		if err := copyEntry(src, dst, filepath.FromSlash(f)); err != nil {
			return fmt.Errorf("copy %s: %w", f, err)
		}
	}
	return nil
}
