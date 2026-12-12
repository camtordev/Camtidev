//go:build integration

package ingest_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/ingest"
	"github.com/camtordev/bunji/internal/ingest/ingesttest"
)

// TestING02_1_SubmoduleAtReferencedCommit covers T-ING-02.1 (CA-ING-02.1): the submodule in the copy is at the
// commit the superproject references, even when the submodule has moved on.
func TestING02_1_SubmoduleAtReferencedCommit(t *testing.T) {
	lib := ingesttest.NewRepo(t)
	lib.Write("lib.txt", "v1\n")
	pinned := lib.Commit("lib v1")
	root := ingesttest.NewRepo(t)
	root.Write("app.txt", "app\n")
	root.Git("-c", "protocol.file.allow=always", "submodule", "add", "--quiet", lib.Dir, "vendor/lib")
	sha := root.Commit("add submodule")
	lib.Write("lib.txt", "v2\n")
	lib.Commit("lib v2") // the dev's submodule source moved on after the superproject pinned v1

	_, dst := materialize(t, ingest.Source{Path: root.Dir, Ref: sha})

	assert.Equal(t, "v1\n", read(t, filepath.Join(dst, "vendor", "lib", "lib.txt")))
	assert.Equal(t, "app\n", read(t, filepath.Join(dst, "app.txt")))
	assert.NoDirExists(t, filepath.Join(dst, ".git"))
	assert.NoFileExists(t, filepath.Join(dst, "vendor", "lib", ".git"))
	assert.NotEmpty(t, pinned)
}

// lfsRepo commits a binary tracked by Git LFS and returns the repository, the commit and the hash of the
// real content.
func lfsRepo(t *testing.T) (*ingesttest.Repo, string, string) {
	t.Helper()
	if _, err := exec.LookPath("git-lfs"); err != nil {
		t.Skip("git-lfs is not installed")
	}
	r := ingesttest.NewRepo(t)
	r.Git("lfs", "install", "--local")
	r.Git("lfs", "track", "*.bin")
	blob := make([]byte, 4096)
	for i := range blob {
		blob[i] = byte(i * 7)
	}
	require.NoError(t, os.WriteFile(filepath.Join(r.Dir, "model.bin"), blob, 0o600))
	r.Write("readme.txt", "hello\n")
	sha := r.Commit("add lfs binary")
	sum := sha256.Sum256(blob)
	return r, sha, hex.EncodeToString(sum[:])
}

// TestING02_2_LFSContentIsDownloaded covers T-ING-02.2 (CA-ING-02.2): the copy holds the real binary, not the
// pointer.
func TestING02_2_LFSContentIsDownloaded(t *testing.T) {
	r, sha, want := lfsRepo(t)

	_, dst := materialize(t, ingest.Source{Path: r.Dir, Ref: sha})

	data, err := os.ReadFile(filepath.Join(dst, "model.bin"))
	require.NoError(t, err)
	got := sha256.Sum256(data)
	assert.Equal(t, want, hex.EncodeToString(got[:]))
}

// TestING02_3_MissingLFSFailsClearly covers T-ING-02.3 (CA-ING-02.3): without git-lfs the ingest stops before
// copying and the error names Git LFS.
func TestING02_3_MissingLFSFailsClearly(t *testing.T) {
	r, sha, _ := lfsRepo(t)
	gitPath, err := exec.LookPath("git")
	require.NoError(t, err)
	bin := t.TempDir()
	require.NoError(t, os.Symlink(gitPath, filepath.Join(bin, "git")))
	t.Setenv("PATH", bin)
	dst := filepath.Join(t.TempDir(), "src")

	_, err = newIngestor(t).Materialize(context.Background(), ingest.Source{Path: r.Dir, Ref: sha}, dst)

	require.ErrorIs(t, err, ingest.ErrLFSMissing)
	assert.Contains(t, err.Error(), "Git LFS")
	assert.NoDirExists(t, dst)
}

// TestING02_1_WorkingTreeCopiesInitializedSubmodule covers the current-state half of CA-ING-02.1: the content
// of an initialized submodule reaches the copy, without its .git file or its ignored files.
func TestING02_1_WorkingTreeCopiesInitializedSubmodule(t *testing.T) {
	lib := ingesttest.NewRepo(t)
	lib.Write("lib.txt", "v1\n")
	lib.Commit("lib v1")
	root := ingesttest.NewRepo(t)
	root.Git("-c", "protocol.file.allow=always", "submodule", "add", "--quiet", lib.Dir, "vendor/lib")
	root.Commit("add submodule")
	require.NoError(t, os.WriteFile(filepath.Join(root.Dir, "vendor", "lib", ".env"), []byte("SECRET=1\n"), 0o600))

	_, dst := materialize(t, ingest.Source{Path: root.Dir})

	assert.Equal(t, "v1\n", read(t, filepath.Join(dst, "vendor", "lib", "lib.txt")))
	assert.NoFileExists(t, filepath.Join(dst, "vendor", "lib", ".git"))
	assert.NoFileExists(t, filepath.Join(dst, "vendor", "lib", ".env"))
}
