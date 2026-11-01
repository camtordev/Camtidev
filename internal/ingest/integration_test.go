//go:build integration

package ingest_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/camtidev/internal/ingest"
	"github.com/camtordev/camtidev/internal/ingest/ingesttest"
)

// sampleRepo commits a small web project with secrets, an ignored folder and a symbolic link.
func sampleRepo(t *testing.T) (*ingesttest.Repo, string) {
	t.Helper()
	r := ingesttest.NewRepo(t)
	r.Write("app/routes.php", "<?php // v1\n")
	r.Write(".gitignore", "vendor/\n*.log\n")
	r.Write(".env.example", "APP_KEY=\n")
	r.Write("config/.env.testing", "DB_PASSWORD=committed-secret\n")
	require.NoError(t, os.Symlink("app/routes.php", filepath.Join(r.Dir, "routes-link")))
	sha := r.Commit("initial")
	r.Write(".env", "APP_KEY=base64:local-secret\n")
	r.Write(".env.local", "TOKEN=local\n")
	r.Write("vendor/lib.php", "ignored\n")
	return r, sha
}

func materialize(t *testing.T, src ingest.Source) (ingest.Identity, string) {
	t.Helper()
	dst := filepath.Join(t.TempDir(), "workspace", "ingest", "src")
	id, err := newIngestor(t).Materialize(context.Background(), src, dst)
	require.NoError(t, err)
	return id, dst
}

func read(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	return string(data)
}

func TestCLI03_OriginalUnchanged(t *testing.T) {
	r, sha := sampleRepo(t)
	r.Write("app/routes.php", "<?php // uncommitted\n")
	r.Write("app/new.php", "<?php // untracked\n")
	// Rewriting a tracked file with the same content leaves its index entry stale: a status that
	// refreshed the index would write .git/index.
	r.Write(".gitignore", "vendor/\n*.log\n")
	old := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	require.NoError(t, os.Chtimes(filepath.Join(r.Dir, ".gitignore"), old, old))
	before := r.State()
	modes := map[string]ingest.Source{
		"commit":       {Path: r.Dir, Ref: sha},
		"branch":       {Path: r.Dir, Ref: "main"},
		"working tree": {Path: r.Dir},
	}
	for name, src := range modes {
		t.Run("T-CLI-03.1 T-ING-01.1 "+name+" leaves status and every file identical", func(t *testing.T) {
			_, _ = materialize(t, src)
			assert.Equal(t, before, r.State())
		})
	}
}

func TestCLI03_CommitContent(t *testing.T) {
	t.Run("CA-CLI-03.1 commit mode copies the commit, not the work tree", func(t *testing.T) {
		r, sha := sampleRepo(t)
		r.Write("app/routes.php", "<?php // uncommitted\n")
		id, dst := materialize(t, ingest.Source{Path: r.Dir, Ref: sha})
		assert.Equal(t, ingest.ModeCommit, id.Mode)
		assert.Equal(t, sha, id.SHA)
		assert.True(t, id.Reproducible)
		assert.Equal(t, "<?php // v1\n", read(t, filepath.Join(dst, "app", "routes.php")))
		target, err := os.Readlink(filepath.Join(dst, "routes-link"))
		require.NoError(t, err)
		assert.Equal(t, "app/routes.php", target)
		assert.FileExists(t, filepath.Join(dst, ".env.example"))
		assert.NoFileExists(t, filepath.Join(dst, "config", ".env.testing"), "CA-ING-01.2 committed .env file")
		assert.NoDirExists(t, filepath.Join(dst, ".git"))
	})
}

func TestCLI03_UncommittedChanges(t *testing.T) {
	t.Run("T-CLI-03.2 the change is in the copy and the analysis is not reproducible", func(t *testing.T) {
		r, _ := sampleRepo(t)
		r.Write("app/routes.php", "<?php // uncommitted\n")
		id, dst := materialize(t, ingest.Source{Path: r.Dir})
		assert.Equal(t, ingest.ModeWorkingTree, id.Mode)
		assert.False(t, id.Reproducible)
		assert.NotEmpty(t, id.DirtyHash)
		assert.Equal(t, "<?php // uncommitted\n", read(t, filepath.Join(dst, "app", "routes.php")))
	})
	t.Run("CA-ING-03.3 a deleted tracked file is a change and is not copied", func(t *testing.T) {
		r, _ := sampleRepo(t)
		r.Remove("app/routes.php")
		id, dst := materialize(t, ingest.Source{Path: r.Dir})
		assert.False(t, id.Reproducible)
		assert.NoFileExists(t, filepath.Join(dst, "app", "routes.php"))
	})
}

func TestCLI03_UntrackedAndIgnored(t *testing.T) {
	t.Run("T-CLI-03.3 the new file is included and the ignored one is not", func(t *testing.T) {
		r, _ := sampleRepo(t)
		r.Write("app/new.php", "<?php // untracked\n")
		r.Write("debug.log", "ignored\n")
		id, dst := materialize(t, ingest.Source{Path: r.Dir})
		assert.False(t, id.Reproducible)
		assert.Equal(t, "<?php // untracked\n", read(t, filepath.Join(dst, "app", "new.php")))
		assert.NoFileExists(t, filepath.Join(dst, "debug.log"))
		assert.NoDirExists(t, filepath.Join(dst, "vendor"))
		assert.FileExists(t, filepath.Join(dst, ".env.example"))
		assert.NoFileExists(t, filepath.Join(dst, ".env"), "CA-ING-01.2")
		assert.NoFileExists(t, filepath.Join(dst, ".env.local"), "CA-ING-01.2")
		assert.NoFileExists(t, filepath.Join(dst, "config", ".env.testing"), "CA-ING-01.2")
	})
}

func TestING03_CleanStateMatchesCommit(t *testing.T) {
	t.Run("CA-ING-03.1 a clean current state has the key of its commit", func(t *testing.T) {
		r, sha := sampleRepo(t)
		ing := newIngestor(t)
		working, err := ing.Identify(context.Background(), ingest.Source{Path: r.Dir, ConfigHash: "c"})
		require.NoError(t, err)
		commit, err := ing.Identify(context.Background(), ingest.Source{Path: r.Dir, Ref: sha, ConfigHash: "c"})
		require.NoError(t, err)
		assert.True(t, working.Reproducible, "only excluded .env files and ignored files changed")
		assert.Equal(t, commit.Key, working.Key)
		again, err := ing.Identify(context.Background(), ingest.Source{Path: r.Dir, ConfigHash: "c"})
		require.NoError(t, err)
		assert.Equal(t, working, again)
	})
	t.Run("CA-ING-03.3 materialize returns the identity computed beforehand", func(t *testing.T) {
		r, _ := sampleRepo(t)
		r.Write("app/new.php", "x")
		want, err := newIngestor(t).Identify(context.Background(), ingest.Source{Path: r.Dir})
		require.NoError(t, err)
		got, _ := materialize(t, ingest.Source{Path: r.Dir})
		assert.Equal(t, want, got)
	})
}

func TestING01_WritesOnlyInWorkspace(t *testing.T) {
	t.Run("T-ING-01.3 no write outside the workspace", func(t *testing.T) {
		r, sha := sampleRepo(t)
		r.Write("app/new.php", "x")
		outside := filepath.Dir(r.Dir)
		tmp, home := t.TempDir(), t.TempDir()
		t.Setenv("TMPDIR", tmp)
		t.Setenv("HOME", home)
		workspace := filepath.Join(t.TempDir(), "workspace")
		before := ingesttest.Tree(t, outside)
		ing := newIngestor(t)
		for i, src := range []ingest.Source{{Path: r.Dir, Ref: sha}, {Path: r.Dir}} {
			_, err := ing.Materialize(context.Background(), src, filepath.Join(workspace, string(rune('a'+i))))
			require.NoError(t, err)
		}
		assert.Equal(t, before, ingesttest.Tree(t, outside), "repository folder and its parent")
		assert.Equal(t, map[string]string{".": ingesttest.Tree(t, tmp)["."]}, ingesttest.Tree(t, tmp), "TMPDIR")
		assert.Equal(t, map[string]string{".": ingesttest.Tree(t, home)["."]}, ingesttest.Tree(t, home), "HOME")
	})
}

func TestIngestErrors(t *testing.T) {
	r, _ := sampleRepo(t)
	ing := newIngestor(t)
	t.Run("unknown reference is named", func(t *testing.T) {
		_, err := ing.Identify(context.Background(), ingest.Source{Path: r.Dir, Ref: "v9.9.9"})
		require.ErrorIs(t, err, ingest.ErrUnknownRef)
		assert.Contains(t, err.Error(), "v9.9.9")
	})
	t.Run("option-shaped reference is rejected", func(t *testing.T) {
		_, err := ing.Identify(context.Background(), ingest.Source{Path: r.Dir, Ref: "--output=/tmp/x"})
		require.ErrorIs(t, err, ingest.ErrInvalidSource)
	})
	t.Run("CA-CLI-03.4 a folder inside the repository is not its root", func(t *testing.T) {
		_, err := ing.Identify(context.Background(), ingest.Source{Path: filepath.Join(r.Dir, "app")})
		require.ErrorIs(t, err, ingest.ErrNotGitRepo)
	})
	t.Run("destination must be empty", func(t *testing.T) {
		dst := t.TempDir()
		require.NoError(t, os.WriteFile(filepath.Join(dst, "x"), nil, 0o600))
		_, err := ing.Materialize(context.Background(), ingest.Source{Path: r.Dir}, dst)
		require.ErrorIs(t, err, ingest.ErrDestination)
	})
	t.Run("repository without commits", func(t *testing.T) {
		empty := ingesttest.NewRepo(t)
		_, err := ing.Identify(context.Background(), ingest.Source{Path: empty.Dir})
		require.ErrorIs(t, err, ingest.ErrUnknownRef)
	})
}
