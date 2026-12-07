package dbclone

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

const (
	sqliteTemplate = "template.sqlite"
	sqliteClones   = "clones"
)

type sqlite struct {
	cfg Config
	rec *recorder
}

// MakeTemplate copies the database file (Config.Database is its path) to the template, read only.
func (s *sqlite) MakeTemplate(_ context.Context) error {
	if err := os.MkdirAll(filepath.Join(s.cfg.Dir, sqliteClones), 0o700); err != nil {
		return fmt.Errorf("dbclone: sqlite: %w", err)
	}
	dst := filepath.Join(s.cfg.Dir, sqliteTemplate)
	_ = os.Chmod(dst, 0o600)
	if err := copyFile(s.cfg.Database, dst, 0o444); err != nil {
		return fmt.Errorf("dbclone: sqlite template: %w", err)
	}
	return nil
}

func (s *sqlite) Clone(_ context.Context, name string) (Target, error) {
	if err := checkName(name); err != nil {
		return Target{}, err
	}
	start := s.cfg.Clock.Now()
	dst := filepath.Join(s.cfg.Dir, sqliteClones, name+".sqlite")
	if err := copyFile(filepath.Join(s.cfg.Dir, sqliteTemplate), dst, 0o600); err != nil {
		return Target{}, fmt.Errorf("dbclone: sqlite clone: %w", err)
	}
	d := s.cfg.Clock.Now().Sub(start)
	s.rec.add(name, MethodFileCopy, d)
	return Target{Database: dst, Method: MethodFileCopy, Duration: d, DSN: "file:" + dst}, nil
}

func (s *sqlite) Drop(_ context.Context, name string) error {
	if err := checkName(name); err != nil {
		return err
	}
	err := os.Remove(filepath.Join(s.cfg.Dir, sqliteClones, name+".sqlite"))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("dbclone: sqlite drop: %w", err)
	}
	return nil
}

func copyFile(src, dst string, mode os.FileMode) (err error) {
	in, err := os.Open(src)
	if err != nil {
		return fmt.Errorf("open %s: %w", src, err)
	}
	defer func() { _ = in.Close() }()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return fmt.Errorf("create %s: %w", dst, err)
	}
	defer func() {
		if cerr := out.Close(); err == nil && cerr != nil {
			err = fmt.Errorf("close %s: %w", dst, cerr)
		}
	}()
	if _, err := io.Copy(out, in); err != nil {
		return fmt.Errorf("copy to %s: %w", dst, err)
	}
	return nil
}
