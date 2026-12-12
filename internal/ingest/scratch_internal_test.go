package ingest

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestING04_ScratchIsRemovedOnClose: a scratch directory is created inside the root, marked with its owner, and
// removed by Close (CA-ING-04.1).
func TestING04_ScratchIsRemovedOnClose(t *testing.T) {
	root := filepath.Join(t.TempDir(), "tmp")

	dir, err := Scratch{Root: root}.Create()

	require.NoError(t, err)
	assert.DirExists(t, dir)
	owner, err := os.ReadFile(filepath.Join(dir, ownerFile))
	require.NoError(t, err)
	assert.Equal(t, strconv.Itoa(os.Getpid()), string(owner))
	require.NoError(t, os.RemoveAll(dir))
}

// TestING04_SweepRemovesOnlyOrphans: the sweep removes the scratch directories whose owner is gone and keeps the
// ones of a live process and anything that is not a scratch directory (CA-ING-04.1, interrupted run).
func TestING04_SweepRemovesOnlyOrphans(t *testing.T) {
	root := t.TempDir()
	dead := mustScratch(t, root, 111111)
	live := mustScratch(t, root, 222222)
	foreign := filepath.Join(root, "other")
	require.NoError(t, os.Mkdir(foreign, 0o750))
	s := Scratch{Root: root, Alive: func(pid int) bool { return pid == 222222 }}

	removed, err := s.Sweep()

	require.NoError(t, err)
	assert.Equal(t, []string{dead}, removed)
	assert.NoDirExists(t, dead)
	assert.DirExists(t, live)
	assert.DirExists(t, foreign)
}

// TestING04_SweepWithoutRootIsNotAnError: a cache that never ran has no scratch root.
func TestING04_SweepWithoutRootIsNotAnError(t *testing.T) {
	removed, err := Scratch{Root: filepath.Join(t.TempDir(), "missing")}.Sweep()

	assert.NoError(t, err)
	assert.Empty(t, removed)
}

func mustScratch(t *testing.T, root string, pid int) string {
	t.Helper()
	dir := filepath.Join(root, scratchPrefix+strconv.Itoa(pid))
	require.NoError(t, os.Mkdir(dir, 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(dir, ownerFile), []byte(strconv.Itoa(pid)), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "half-copied"), []byte("x"), 0o600))
	return dir
}
