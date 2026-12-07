//go:build integration

package ingest_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/camtordev/camtidev/internal/ingest"
	"github.com/stretchr/testify/require"
)

const scratchHelperEnv = "CAMTIDEV_SCRATCH_HELPER"

// TestScratchHelper is the child process of T-ING-04.1: it creates a scratch directory and waits to be killed.
func TestScratchHelper(t *testing.T) {
	root := os.Getenv(scratchHelperEnv)
	if root == "" {
		t.Skip("helper process only")
	}
	dir, err := (ingest.Scratch{Root: root}).Create()
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(root, "ready"), []byte(dir), 0o600))
	time.Sleep(time.Minute)
}

// TestING04_1_KilledProcessScratchIsSweptByTheNextRun covers T-ING-04.1 (CA-ING-04.1): a process killed with
// SIGKILL cannot clean up, and the next run removes what it left.
func TestING04_1_KilledProcessScratchIsSweptByTheNextRun(t *testing.T) {
	root := t.TempDir()
	cmd := exec.Command(os.Args[0], "-test.run=^TestScratchHelper$")
	cmd.Env = append(os.Environ(), scratchHelperEnv+"="+root)
	require.NoError(t, cmd.Start())
	require.Eventually(t, func() bool { _, err := os.Stat(filepath.Join(root, "ready")); return err == nil },
		10*time.Second, 20*time.Millisecond)
	orphan, err := os.ReadFile(filepath.Join(root, "ready"))
	require.NoError(t, err)
	require.DirExists(t, string(orphan))

	require.NoError(t, cmd.Process.Kill())
	_, _ = cmd.Process.Wait()

	removed, err := (ingest.Scratch{Root: root}).Sweep()
	require.NoError(t, err)
	require.Len(t, removed, 1)
	require.NoDirExists(t, string(orphan))
	require.True(t, strings.HasPrefix(filepath.Base(removed[0]), "camtidev-tmp-"))
}
