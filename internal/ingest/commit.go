package ingest

import (
	"archive/tar"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
)

// extractCommit writes the tree of sha into out. It reads the commit with `git archive`, which only
// reads the object database: unlike `git worktree add`, it leaves no trace in the repository of the dev
// (CA-CLI-03.1, CA-ING-01.1).
func extractCommit(ctx context.Context, repo git, sha string, out *os.Root) error {
	return repo.stream(ctx, func(r io.Reader) error {
		return untar(ctx, r, out)
	}, "archive", "--format=tar", sha)
}

// untar writes the entries of a tar stream into out, skipping excluded paths (CA-ING-01.2). Paths
// that are not local are rejected, and os.Root keeps every write inside out (CA-ING-01.3).
func untar(ctx context.Context, r io.Reader, out *os.Root) error {
	tr := tar.NewReader(r)
	for {
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("ingest: extract: %w", err)
		}
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("ingest: read archive: %w", err)
		}
		if err := writeEntry(tr, hdr, out); err != nil {
			return err
		}
	}
}

func writeEntry(tr *tar.Reader, hdr *tar.Header, out *os.Root) error {
	name := path.Clean(hdr.Name)
	if hdr.Typeflag == tar.TypeXGlobalHeader || name == "." || Excluded(name) {
		return nil
	}
	if !filepath.IsLocal(filepath.FromSlash(name)) {
		return fmt.Errorf("%w: archive entry %q escapes the copy", ErrDestination, hdr.Name)
	}
	rel := filepath.FromSlash(name)
	var err error
	switch hdr.Typeflag {
	case tar.TypeDir:
		err = out.MkdirAll(rel, 0o755)
	case tar.TypeReg:
		err = writeFile(out, rel, tr, fs.FileMode(hdr.Mode).Perm())
	case tar.TypeSymlink:
		err = writeSymlink(out, rel, hdr.Linkname)
	}
	if err != nil {
		return fmt.Errorf("ingest: extract %s: %w", name, err)
	}
	return nil
}

// writeFile creates rel in out with the content of r. The owner can always write the copy.
func writeFile(out *os.Root, rel string, r io.Reader, perm fs.FileMode) error {
	if err := out.MkdirAll(filepath.Dir(rel), 0o755); err != nil {
		return fmt.Errorf("create parent: %w", err)
	}
	f, err := out.OpenFile(rel, os.O_CREATE|os.O_EXCL|os.O_WRONLY, perm|0o200)
	if err != nil {
		return fmt.Errorf("create: %w", err)
	}
	_, werr := io.Copy(f, r)
	cerr := f.Close()
	if err := errors.Join(werr, cerr); err != nil {
		return fmt.Errorf("write: %w", err)
	}
	return nil
}

// writeSymlink recreates a symbolic link as it is in the repository. os.Root never follows it out of
// the copy for later writes.
func writeSymlink(out *os.Root, rel, target string) error {
	if err := out.MkdirAll(filepath.Dir(rel), 0o755); err != nil {
		return fmt.Errorf("create parent: %w", err)
	}
	if err := out.Symlink(target, rel); err != nil {
		return fmt.Errorf("symlink: %w", err)
	}
	return nil
}
