package ingest

import (
	"archive/tar"
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// tarOf builds a tar stream with one regular file per name, as `git archive` writes it.
func tarOf(t *testing.T, names ...string) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	require.NoError(t, tw.WriteHeader(&tar.Header{Typeflag: tar.TypeXGlobalHeader, Name: "pax_global_header",
		PAXRecords: map[string]string{"comment": "abc"}}))
	for _, name := range names {
		body := "content of " + name
		require.NoError(t, tw.WriteHeader(&tar.Header{Typeflag: tar.TypeReg, Name: name, Mode: 0o644,
			Size: int64(len(body))}))
		_, err := tw.Write([]byte(body))
		require.NoError(t, err)
	}
	require.NoError(t, tw.Close())
	return &buf
}

func TestING01_EnvFilesNotCopied(t *testing.T) {
	t.Run("T-ING-01.2 commit mode keeps only .env.example", func(t *testing.T) {
		dst := t.TempDir()
		out, err := os.OpenRoot(dst)
		require.NoError(t, err)
		defer func() { _ = out.Close() }()
		stream := tarOf(t, ".env", ".env.local", ".env.example", "app/main.go", "api/.env.production")
		require.NoError(t, untar(context.Background(), stream, out))

		assert.FileExists(t, filepath.Join(dst, ".env.example"))
		assert.FileExists(t, filepath.Join(dst, "app", "main.go"))
		for _, name := range []string{".env", ".env.local", "api/.env.production", "pax_global_header"} {
			assert.NoFileExists(t, filepath.Join(dst, filepath.FromSlash(name)))
		}
	})
	t.Run("T-ING-01.2 current state list keeps only .env.example", func(t *testing.T) {
		got := keepCopied([]string{".env", ".env.local", ".env.example", "README.md", "vendor/", ".env/bin/x"})
		assert.Equal(t, []string{".env.example", "README.md"}, got)
	})
}

func TestING01_ArchiveCannotEscape(t *testing.T) {
	t.Run("CA-ING-01.3 entries outside the copy are rejected", func(t *testing.T) {
		parent := t.TempDir()
		dst := filepath.Join(parent, "copy")
		require.NoError(t, os.Mkdir(dst, 0o750))
		out, err := os.OpenRoot(dst)
		require.NoError(t, err)
		defer func() { _ = out.Close() }()
		err = untar(context.Background(), tarOf(t, "../outside.txt"), out)
		require.ErrorIs(t, err, ErrDestination)
		assert.NoFileExists(t, filepath.Join(parent, "outside.txt"))
	})
}

func TestExcluded(t *testing.T) {
	cases := map[string]bool{
		".env": true, ".env.local": true, "config/.env.testing": true, ".env.example": false,
		"docs/.env.example": false, ".envrc": false, "env.go": false, ".env/lib/site.py": true,
	}
	for name, want := range cases {
		assert.Equal(t, want, Excluded(name), name)
	}
}

func baseIdentity() Identity {
	return Identity{RepoID: "file:///work/app", SHA: "1111111111111111111111111111111111111111",
		ToolVersion: "1.0.0", ConfigHash: "cfg-a", Mode: ModeWorkingTree}
}

func TestING03_SameInputsSameKey(t *testing.T) {
	t.Run("T-ING-03.1 two equal ingests give equal keys", func(t *testing.T) {
		changes := []change{{path: "a.txt", sum: "s1"}, {path: "b.txt", sum: ""}}
		reordered := []change{changes[1], changes[0]}
		assert.Equal(t, withKey(baseIdentity(), changes).Key, withKey(baseIdentity(), reordered).Key)
		assert.Equal(t, withKey(baseIdentity(), nil).Key, withKey(baseIdentity(), nil).Key)
		assert.Len(t, withKey(baseIdentity(), nil).Key, 64)
	})
}

func TestING03_EachComponentChangesKey(t *testing.T) {
	t.Run("T-ING-03.2 varying each of the four components", func(t *testing.T) {
		base := KeyParts{RepoID: "file:///work/app", SHA: "abc", ToolVersion: "1.0.0", ConfigHash: "cfg"}
		original := Key(base)
		variants := []KeyParts{base, base, base, base}
		variants[0].RepoID = "file:///work/other"
		variants[1].SHA = "abd"
		variants[2].ToolVersion = "1.0.1"
		variants[3].ConfigHash = "cfg2"
		seen := map[string]bool{original: true}
		for i, v := range variants {
			k := Key(v)
			assert.NotEqual(t, original, k, "component %d", i)
			assert.False(t, seen[k], "variant %d collides", i)
			seen[k] = true
		}
	})
	t.Run("CA-ING-03.2 components cannot shift into each other", func(t *testing.T) {
		a := Key(KeyParts{RepoID: "ab", SHA: "c"})
		b := Key(KeyParts{RepoID: "a", SHA: "bc"})
		assert.NotEqual(t, a, b)
	})
}

func TestING03_DirtyStateKey(t *testing.T) {
	t.Run("T-ING-03.3 two different uncommitted changes", func(t *testing.T) {
		clean := withKey(baseIdentity(), nil)
		one := withKey(baseIdentity(), []change{{path: "app.php", sum: "content-1"}})
		two := withKey(baseIdentity(), []change{{path: "app.php", sum: "content-2"}})
		assert.True(t, clean.Reproducible)
		assert.Empty(t, clean.DirtyHash)
		assert.False(t, one.Reproducible)
		assert.False(t, two.Reproducible)
		assert.NotEqual(t, one.Key, two.Key)
		assert.NotEqual(t, clean.Key, one.Key)
		assert.NotEmpty(t, one.DirtyHash)
	})
}

// Editing only the review decisions keeps the key: the review stage rereads them (HU-REG-03).
func TestING03_ReviewFileDoesNotChangeKey(t *testing.T) {
	clean := withKey(baseIdentity(), nil)
	review := withKey(baseIdentity(), []change{{path: ReviewFile, sum: "decisions-1"}})
	both := withKey(baseIdentity(), []change{{path: ReviewFile, sum: "d"}, {path: "app.php", sum: "content-1"}})
	code := withKey(baseIdentity(), []change{{path: "app.php", sum: "content-1"}})
	assert.Equal(t, clean.Key, review.Key)
	assert.Equal(t, code.Key, both.Key)
}
