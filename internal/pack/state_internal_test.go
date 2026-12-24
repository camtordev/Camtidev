package pack

import (
	"archive/tar"
	"bytes"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// CA-EMP-01.1: what the application wrote is data; what its process left behind, and what other programs of the
// container wrote, is not.
func TestEMP01_1_ChangedState(t *testing.T) {
	diff := `C /app
A /app/db.sqlite3
C /app/storage
A /app/storage/app/public/cat.png
A /app/storage/framework/views/1.php
A /app/storage/logs/laravel.log
A /app/tmp/pids/server.pid
A /app/node_modules/.cache/x
D /app/deleted.txt
A /data/shop.db
A /var/lib/dpkg/a.db
A /home/x/notes.txt
A /tmp/bunji-laravel-config.php`

	got := changedState(diff, "/app")

	assert.Equal(t, map[string]bool{"app/db.sqlite3": true, "app/storage": true,
		"app/storage/app/public/cat.png": true, "data/shop.db": true}, got)
	assert.Equal(t, map[string]bool{"data/shop.db": true, "app/db.sqlite3": true}, changedState(diff, "/"))
}

// CA-EMP-01.1: the archive keeps the owner and the mode of each file, and folders alone are no data.
func TestEMP01_1_KeepState(t *testing.T) {
	var all bytes.Buffer
	w := tar.NewWriter(&all)
	for _, h := range []tar.Header{{Name: "app/", Typeflag: tar.TypeDir, Mode: 0o755},
		{Name: "app/db.sqlite3", Typeflag: tar.TypeReg, Mode: 0o640, Uid: 33, Size: 3},
		{Name: "etc/passwd", Typeflag: tar.TypeReg, Size: 3}} {
		require.NoError(t, w.WriteHeader(&h))
		if h.Size > 0 {
			_, err := w.Write([]byte("abc"))
			require.NoError(t, err)
		}
	}
	require.NoError(t, w.Close())
	file := filepath.Join(t.TempDir(), "s.tar")

	found, err := keep(bytes.NewReader(all.Bytes()), map[string]bool{"app": true, "app/db.sqlite3": true}, file)

	require.NoError(t, err)
	assert.True(t, found)
	f, err := os.Open(file)
	require.NoError(t, err)
	defer func() { _ = f.Close() }()
	r := tar.NewReader(f)
	dir, err := r.Next()
	require.NoError(t, err)
	assert.Equal(t, "app/", dir.Name)
	db, err := r.Next()
	require.NoError(t, err)
	assert.Equal(t, []any{"app/db.sqlite3", 33, int64(0o640)}, []any{db.Name, db.Uid, db.Mode})
	_, err = r.Next()
	assert.ErrorIs(t, err, io.EOF)

	found, err = keep(bytes.NewReader(all.Bytes()), map[string]bool{"app": true}, file)
	require.NoError(t, err)
	assert.False(t, found)
}
