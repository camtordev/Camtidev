package sandbox

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
)

// Leases record which process owns each running sandbox, so that the sweep of another one does not take it for a
// leftover: two generations at the same time destroyed each other. A process that dies leaves its record behind, and
// that is no longer an owner.
type Leases struct {
	// Dir is where the records are, one file per run; empty means a folder of the temporary ones, shared by every
	// process of the user.
	Dir string
}

func (l Leases) path(run string) string {
	dir := l.Dir
	if dir == "" {
		dir = filepath.Join(os.TempDir(), "bunji-runs-"+strconv.Itoa(os.Getuid()))
	}
	return filepath.Join(dir, filepath.Base(run))
}

// Hold records that this process owns run.
func (l Leases) Hold(run string) error {
	file := l.path(run)
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return fmt.Errorf("sandbox: record the run: %w", err)
	}
	if err := os.WriteFile(file, []byte(strconv.Itoa(os.Getpid())), 0o600); err != nil {
		return fmt.Errorf("sandbox: record the run: %w", err)
	}
	return nil
}

// Release forgets the owner of run.
func (l Leases) Release(run string) { _ = os.Remove(l.path(run)) }

// HeldByOther reports whether another process that is still alive owns run.
func (l Leases) HeldByOther(run string) bool {
	data, err := os.ReadFile(l.path(run))
	if err != nil {
		return false
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	return err == nil && pid != os.Getpid() && alive(pid)
}

func alive(pid int) bool {
	p, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	if runtime.GOOS == "windows" {
		return true // there it only finds the ones that run
	}
	err = p.Signal(syscall.Signal(0))
	return err == nil || errors.Is(err, os.ErrPermission)
}
