package telemetry

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"sync"
)

// UsageFileName is the name of the usage file inside the workspace.
const UsageFileName = "usage.jsonl"

// usageFilePerm keeps the usage file private to the dev.
const usageFilePerm = 0o600

// FileStore is the UsageStore of the CLI: one JSON record per line in a workspace file.
// It is safe for concurrent use within one process.
type FileStore struct {
	path string
	mu   sync.Mutex
}

var _ UsageStore = (*FileStore)(nil)

// NewFileStore returns a store backed by the file at path. The file is created on first append.
func NewFileStore(path string) *FileStore {
	return &FileStore{path: path}
}

// Path returns the file that backs the store.
func (s *FileStore) Path() string { return s.path }

// Append writes rec as one JSON line at the end of the file.
func (s *FileStore) Append(ctx context.Context, rec UsageRecord) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("append usage: %w", err)
	}
	line, err := json.Marshal(rec)
	if err != nil {
		return fmt.Errorf("append usage: %w: %w", ErrStore, err)
	}
	line = append(line, '\n')
	s.mu.Lock()
	defer s.mu.Unlock()
	f, err := os.OpenFile(s.path, os.O_APPEND|os.O_CREATE|os.O_RDWR, usageFilePerm)
	if err != nil {
		return fmt.Errorf("append usage: %w: %w", ErrStore, err)
	}
	if err := writeLine(f, line); err != nil {
		_ = f.Close()
		return fmt.Errorf("append usage: %w: %w", ErrStore, err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("append usage: %w: %w", ErrStore, err)
	}
	return nil
}

// writeLine appends line, first closing an unterminated tail left by an interrupted write so the
// new record never shares a line with it.
func writeLine(f *os.File, line []byte) error {
	info, err := f.Stat()
	if err != nil {
		return err
	}
	if size := info.Size(); size > 0 {
		last := make([]byte, 1)
		if _, err := f.ReadAt(last, size-1); err != nil {
			return err
		}
		if last[0] != '\n' {
			line = append([]byte{'\n'}, line...)
		}
	}
	_, err = f.Write(line)
	return err
}

// Load reads every record in file order; a missing file means no records. Lines that do not
// decode, such as the tail of an interrupted write, are skipped: the decoded records are still
// returned, together with an error wrapping ErrMalformedRecord that counts the skipped lines.
func (s *FileStore) Load(ctx context.Context) ([]UsageRecord, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("load usage: %w", err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	f, err := os.Open(s.path)
	if errors.Is(err, fs.ErrNotExist) {
		return []UsageRecord{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("load usage: %w: %w", ErrStore, err)
	}
	defer func() { _ = f.Close() }()
	return readRecords(ctx, bufio.NewReader(f))
}

func readRecords(ctx context.Context, r *bufio.Reader) ([]UsageRecord, error) {
	records := []UsageRecord{}
	skipped, firstBad := 0, 0
	for lineNo := 1; ; lineNo++ {
		if err := ctx.Err(); err != nil {
			return nil, fmt.Errorf("load usage: %w", err)
		}
		line, readErr := r.ReadBytes('\n')
		if readErr != nil && !errors.Is(readErr, io.EOF) {
			return nil, fmt.Errorf("load usage: %w: %w", ErrStore, readErr)
		}
		if line = bytes.TrimSpace(line); len(line) > 0 {
			var rec UsageRecord
			if err := json.Unmarshal(line, &rec); err != nil {
				skipped++
				firstBad = cmp.Or(firstBad, lineNo)
			} else {
				records = append(records, rec)
			}
		}
		if readErr != nil {
			break
		}
	}
	if skipped > 0 {
		return records, fmt.Errorf("load usage: %d lines skipped, first at line %d: %w",
			skipped, firstBad, ErrMalformedRecord)
	}
	return records, nil
}
