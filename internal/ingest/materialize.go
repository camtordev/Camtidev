package ingest

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
)

// job is one copy: the identity to materialize, where to, and how to obtain the repository to read from
// (the repository of the dev, or a fetch of a remote one in the scratch directory).
type job struct {
	id       Identity
	changes  []change
	dst      string
	maxBytes int64
	repo     func(ctx context.Context, scratch string) (git, error)
}

// copyInto extracts the source into a scratch directory and moves the result to dst, so an interrupted copy
// never leaves a half-written dst and the scratch is always removed (CA-ING-04.1).
func (g *GitIngestor) copyInto(ctx context.Context, j job) (err error) {
	id, dst := j.id, j.dst
	_, statErr := os.Stat(dst)
	created := errors.Is(statErr, fs.ErrNotExist)
	probe, err := openDestination(dst) // validates dst: absent or empty
	if err != nil {
		return err
	}
	if err := probe.Close(); err != nil {
		return fmt.Errorf("%w: %w", ErrDestination, err)
	}
	defer func() {
		if err != nil && created {
			_ = os.Remove(dst) // a failed copy leaves no destination it created
		}
	}()
	area := g.scratch
	if area.Root == "" {
		area.Root = filepath.Join(filepath.Dir(dst), ".scratch")
		defer func() { _ = os.Remove(area.Root) }() // only when empty
	}
	scratch, err := area.Create()
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(scratch)) }()
	repo, err := j.repo(ctx, scratch)
	if err != nil {
		return err
	}
	if err := checkSize(ctx, repo, id, j.maxBytes); err != nil {
		return err
	}
	tree := filepath.Join(scratch, "tree")
	out, err := openDestination(tree)
	if err != nil {
		return err
	}
	defer func() { _ = out.Close() }()
	if id.Mode == ModeCommit {
		err = g.copyCommit(ctx, repo, id.SHA, scratch, out)
	} else if err = copyWorkingTree(ctx, repo, out); err == nil {
		err = verifyCopy(out, j.changes)
	}
	if err != nil {
		return err
	}
	return moveTree(tree, dst)
}

// moveTree moves src to the empty dst: a rename, or a copy when both are on different file systems.
func moveTree(src, dst string) error {
	if err := os.Remove(dst); err != nil { // os.Rename refuses an existing directory, even an empty one
		return fmt.Errorf("%w: %w", ErrDestination, err)
	}
	err := os.Rename(src, dst)
	if err == nil {
		return nil
	}
	if !errors.Is(err, syscall.EXDEV) {
		return fmt.Errorf("%w: %w", ErrDestination, err)
	}
	if err := os.CopyFS(dst, os.DirFS(src)); err != nil {
		return fmt.Errorf("%w: copy to destination: %w", ErrDestination, err)
	}
	return nil
}

// copyCommit copies the tree of a commit: with `git archive` when it is plain, with a full checkout in the
// scratch directory when it has submodules or Git LFS files (HU-ING-02).
func (g *GitIngestor) copyCommit(ctx context.Context, repo git, sha, scratch string, out *os.Root) error {
	n, err := commitNeeds(ctx, repo, sha)
	if err != nil {
		return err
	}
	if !n.any() {
		return extractCommit(ctx, repo, sha, out)
	}
	dir := filepath.Join(scratch, "checkout")
	if err := checkoutCommit(ctx, repo, sha, dir, n); err != nil {
		return err
	}
	return copyCheckout(ctx, dir, out)
}
