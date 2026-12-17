package pack

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

// Modes of what the containers read: their processes often run as another user (postgres, nginx), so the
// files they mount must be readable by others.
const (
	sharedDirMode  os.FileMode = 0o755
	sharedFileMode os.FileMode = 0o644
)

func mkdir(dir string) error {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return fmt.Errorf("pack: create %s: %w", dir, err)
	}
	return nil
}

func writeFile(path string, data []byte) error {
	if err := mkdir(filepath.Dir(path)); err != nil {
		return err
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return fmt.Errorf("pack: write %s: %w", path, err)
	}
	return nil
}

// share makes a file or folder of the package readable by the users of the containers that mount it.
func share(path string, mode os.FileMode) error {
	if err := os.Chmod(path, mode); err != nil {
		return fmt.Errorf("pack: chmod %s: %w", path, err)
	}
	return nil
}

// copyTree copies a file or a folder with the permissions of the source; symbolic links are not followed, so
// nothing outside src is copied.
func copyTree(src, dst string) error {
	return filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return fmt.Errorf("pack: copy %s: %w", path, err)
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return fmt.Errorf("pack: copy %s: %w", path, err)
		}
		target := filepath.Join(dst, rel)
		info, err := d.Info()
		if err != nil {
			return fmt.Errorf("pack: copy %s: %w", path, err)
		}
		switch {
		case d.IsDir():
			if err := mkdir(target); err != nil {
				return err
			}
		case d.Type().IsRegular():
			if err := copyFile(path, target); err != nil {
				return err
			}
		default:
			return nil
		}
		return share(target, info.Mode().Perm())
	})
}

func copyFile(src, dst string) (err error) {
	in, err := os.Open(src)
	if err != nil {
		return fmt.Errorf("pack: open %s: %w", src, err)
	}
	defer func() { _ = in.Close() }()
	if err := mkdir(filepath.Dir(dst)); err != nil {
		return err
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return fmt.Errorf("pack: create %s: %w", dst, err)
	}
	defer func() {
		if cerr := out.Close(); cerr != nil && err == nil {
			err = fmt.Errorf("pack: close %s: %w", dst, cerr)
		}
	}()
	if _, err := io.Copy(out, in); err != nil {
		return fmt.Errorf("pack: copy %s: %w", src, err)
	}
	return nil
}
