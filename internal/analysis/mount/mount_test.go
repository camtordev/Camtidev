package mount_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/analysis/mount"
)

// scan writes files, by path relative to the project root, in a temporary project and scans it.
func scan(t *testing.T, files map[string]string) *mount.Table {
	t.Helper()
	dir := t.TempDir()
	for rel, content := range files {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		require.NoError(t, os.MkdirAll(filepath.Dir(p), 0o750))
		require.NoError(t, os.WriteFile(p, []byte(content), 0o600))
	}
	table, err := mount.Scan(context.Background(), dir)
	require.NoError(t, err)
	return table
}

// lineOf returns the 1-based line of the first line of content that contains needle.
func lineOf(t *testing.T, content, needle string) int {
	t.Helper()
	for i, l := range strings.Split(content, "\n") {
		if strings.Contains(l, needle) {
			return i + 1
		}
	}
	t.Fatalf("%q not found", needle)
	return 0
}

// TestJoin writes a route under its prefix the way the frameworks serve it (HU-ANA-04, CA-ANA-04.1).
func TestJoin(t *testing.T) {
	assert.Equal(t, "/auth/login", mount.Join("/auth", "/login"))
	assert.Equal(t, "/accounts/log-in/", mount.Join("accounts/", "log-in/"))
	assert.Equal(t, "/users/", mount.Join("/users", "/"))
	assert.Equal(t, "/users/", mount.Join("/users", ""))
	assert.Equal(t, "/login", mount.Join("", "/login"))
	assert.Equal(t, "/api/users/:id", mount.Join("/api/", "users/:id"))
}

// TestHasPrefix compares segment by segment, so /authors does not start with /auth.
func TestHasPrefix(t *testing.T) {
	assert.True(t, mount.HasPrefix("/auth/login", "/auth"))
	assert.True(t, mount.HasPrefix("/auth", "/auth/"))
	assert.True(t, mount.HasPrefix("/x", ""))
	assert.False(t, mount.HasPrefix("/authors", "/auth"))
	assert.False(t, mount.HasPrefix("/login", "/auth"))
}

// TestScan_NoMountsNoPrefix gives no prefix to a project without mounts, nor to a file the table does not know
// (HU-ANA-04, CA-ANA-04.1: no false prefix when no mount is found).
func TestScan_NoMountsNoPrefix(t *testing.T) {
	table := scan(t, map[string]string{
		"app.py":         "from flask import Flask\napp = Flask(__name__)\n\n@app.route('/login')\ndef login(): pass\n",
		"server.js":      "const app = require('express')()\napp.get('/login', (req, res) => res.send('x'))\n",
		"web/index.html": "<a href='/login'>",
	})

	assert.Nil(t, table.Prefixes("app.py", 4))
	assert.Nil(t, table.Prefixes("server.js", 2))
	assert.Nil(t, table.Prefixes("missing.py", 1))
}

// TestScan_SkipsDependencies does not read the mounts of installed packages.
func TestScan_SkipsDependencies(t *testing.T) {
	table := scan(t, map[string]string{
		"node_modules/pkg/index.js":  "app.use('/vendor', require('./r'))\n",
		"node_modules/pkg/r.js":      "router.get('/x', h)\n",
		"venv/lib/site/urls.py":      "urlpatterns = [path('lib/', include('site.inner'))]\n",
		"venv/lib/site/inner.py":     "urlpatterns = [path('x/', v)]\n",
		"routes/a.js":                "router.get('/a', h)\n",
		"server.js":                  "app.use('/a', require('./routes/a'))\n",
		"node_modules/pkg/README.md": "app.use('/vendor', x)",
	})

	assert.Nil(t, table.Prefixes("node_modules/pkg/r.js", 1))
	assert.Nil(t, table.Prefixes("venv/lib/site/inner.py", 1))
	assert.Equal(t, []string{"/a"}, table.Prefixes("routes/a.js", 1))
}

// TestScan_Cancelled stops when the context is cancelled.
func TestScan_Cancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "a.py"), []byte("x = 1\n"), 0o600))

	_, err := mount.Scan(ctx, dir)

	require.ErrorIs(t, err, context.Canceled)
}
