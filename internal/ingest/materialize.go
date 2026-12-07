package ingest

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

// copyInto extracts the source into a scratch directory and moves the result to dst, so an interrupted copy
// never leaves a half-written dst and the scratch is always removed (CA-ING-04.1).
func (g *GitIngestor) copyInto(ctx context.Context, repo git, id Identity, changes []change, dst string) (err error) {
	probe, err := openDestination(dst) // validates dst: absent or empty
	if err != nil {
		return err
	}
	if err := probe.Close(); err != nil {
		return fmt.Errorf("%w: %w", ErrDestination, err)
	}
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
	tree := filepath.Join(scratch, "tree")
	out, err := openDestination(tree)
	if err != nil {
		return err
	}
	defer func() { _ = out.Close() }()
	if id.Mode == ModeCommit {
		err = extractCommit(ctx, repo, id.SHA, out)
	} else if err = copyWorkingTree(ctx, repo, out); err == nil {
		err = verifyCopy(out, changes)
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
