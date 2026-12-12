package ingest

import (
	"context"
	"errors"
	"fmt"
	"regexp"
)

// ErrLFSMissing reports a repository that needs Git LFS when Git LFS is not installed (CA-ING-02.3).
var ErrLFSMissing = errors.New("ingest: the repository uses Git LFS but Git LFS is not installed")

var lfsFilter = regexp.MustCompile(`(?m)^[^#\n]*\bfilter=lfs\b`)

// checkLFS verifies that `git lfs` runs, before anything is cloned or copied.
func checkLFS(ctx context.Context, repo git) error {
	if _, err := repo.output(ctx, "lfs", "version"); err != nil {
		return fmt.Errorf("%w: %w", ErrLFSMissing, err)
	}
	return nil
}
