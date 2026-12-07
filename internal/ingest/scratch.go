package ingest

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

// scratchPrefix names the scratch directories; ownerFile inside each one holds the PID of its creator.
const (
	scratchPrefix = "camtidev-tmp-"
	ownerFile     = ".owner"
)

// Scratch creates the temporary directories of the ingest, outside the analysis workspaces, and sweeps the ones
// an interrupted run left behind (HU-ING-04). Each directory records the PID that created it.
type Scratch struct {
	// Root holds the scratch directories; it is created on demand.
	Root string
	// Alive reports whether a process exists; nil checks the operating system. Tests inject it.
	Alive func(pid int) bool
}

// Create makes a new scratch directory under Root. Whoever creates it removes it when done.
func (s Scratch) Create() (string, error) {
	if err := os.MkdirAll(s.Root, 0o750); err != nil {
		return "", fmt.Errorf("ingest: scratch root: %w", err)
	}
	pid := strconv.Itoa(os.Getpid())
	dir, err := os.MkdirTemp(s.Root, scratchPrefix+pid+"-")
	if err != nil {
		return "", fmt.Errorf("ingest: scratch dir: %w", err)
	}
	if err := os.WriteFile(filepath.Join(dir, ownerFile), []byte(pid), 0o600); err != nil {
		return "", errors.Join(fmt.Errorf("ingest: scratch owner: %w", err), os.RemoveAll(dir))
	}
	return dir, nil
}

// Sweep removes the scratch directories whose creator no longer runs and returns them. Directories of live
// processes and anything that is not a scratch directory stay. A missing Root is not an error.
func (s Scratch) Sweep() ([]string, error) {
	entries, err := os.ReadDir(s.Root)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("ingest: scratch root: %w", err)
	}
	alive := s.Alive
	if alive == nil {
		alive = processAlive
	}
	var removed []string
	for _, e := range entries {
		dir := filepath.Join(s.Root, e.Name())
		if !e.IsDir() || !strings.HasPrefix(e.Name(), scratchPrefix) {
			continue
		}
		pid, ok := ownerOf(dir)
		if ok && alive(pid) {
			continue
		}
		if err := os.RemoveAll(dir); err != nil {
			return removed, fmt.Errorf("ingest: remove orphan %s: %w", dir, err)
		}
		removed = append(removed, dir)
	}
	return removed, nil
}

// ownerOf reads the PID of a scratch directory; ok is false when the marker is missing or unreadable, which
// means the creator died before writing it.
func ownerOf(dir string) (int, bool) {
	data, err := os.ReadFile(filepath.Join(dir, ownerFile))
	if err != nil {
		return 0, false
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	return pid, err == nil && pid > 0
}

// processAlive reports whether a process with pid exists: signal 0 checks without sending anything.
func processAlive(pid int) bool {
	proc, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	err = proc.Signal(syscall.Signal(0))
	return err == nil || errors.Is(err, syscall.EPERM)
}
