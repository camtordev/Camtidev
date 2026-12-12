package ingest

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// ErrTooLarge reports a repository over the configured size limit (CA-ING-04.2); see *SizeError.
var ErrTooLarge = errors.New("ingest: repository too large")

// SizeError carries the size of the repository and the limit it exceeds.
type SizeError struct {
	// Size is the total size of the files that would be copied, in bytes.
	Size int64
	// Limit is the configured maximum, in bytes.
	Limit int64
}

// Error describes both sizes.
func (e *SizeError) Error() string {
	return fmt.Sprintf("%v: %d bytes, limit %d bytes", ErrTooLarge, e.Size, e.Limit)
}

// Is makes errors.Is(err, ErrTooLarge) true.
func (e *SizeError) Is(target error) bool { return target == ErrTooLarge }

// checkSize fails with *SizeError when the files that would be copied exceed limit; 0 means no limit. It runs
// before anything is copied.
func checkSize(ctx context.Context, repo git, id Identity, limit int64) error {
	if limit <= 0 {
		return nil
	}
	var size int64
	var err error
	if id.Mode == ModeCommit {
		size, err = commitSize(ctx, repo, id.SHA)
	} else {
		size, err = workingSize(ctx, repo)
	}
	if err != nil {
		return err
	}
	if size > limit {
		return &SizeError{Size: size, Limit: limit}
	}
	return nil
}

// commitSize sums the blob sizes of a commit, without the files the ingest excludes.
func commitSize(ctx context.Context, repo git, sha string) (int64, error) {
	out, err := repo.output(ctx, "ls-tree", "-r", "-l", "-z", sha)
	if err != nil {
		return 0, err
	}
	var total int64
	for _, entry := range bytes.Split(out, []byte{0}) {
		meta, path, ok := strings.Cut(string(entry), "\t")
		if !ok || Excluded(path) {
			continue
		}
		fields := strings.Fields(meta) // mode, type, object, size ("-" for a submodule)
		if len(fields) == 4 {
			if n, err := strconv.ParseInt(fields[3], 10, 64); err == nil {
				total += n
			}
		}
	}
	return total, nil
}

// workingSize sums the sizes of the files of the current state.
func workingSize(ctx context.Context, repo git) (int64, error) {
	files, err := workingFiles(ctx, repo)
	if err != nil {
		return 0, err
	}
	var total int64
	for _, rel := range files {
		if info, err := os.Lstat(filepath.Join(repo.repo, rel)); err == nil && info.Mode().IsRegular() {
			total += info.Size()
		}
	}
	return total, nil
}
