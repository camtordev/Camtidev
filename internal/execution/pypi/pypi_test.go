package pypi_test

import (
	"archive/zip"
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/execution/pypi"
)

func wheelOf(t *testing.T, files ...string) string {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for _, f := range files {
		_, err := z.Create(f)
		require.NoError(t, err)
	}
	require.NoError(t, z.Close())
	return b.String()
}

// index is a server with a document for each path; INDEX in one is its address.
func index(t *testing.T, documents map[string]string) *pypi.Client {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		text, ok := documents[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = fmt.Fprint(w, strings.ReplaceAll(text, "INDEX", "http://"+r.Host))
	}))
	t.Cleanup(server.Close)
	return pypi.New(server.URL)
}

// HU-EJE-02: the version of Python is the newest one that the fixed packages were published for.
func TestEJE02_PythonOfTheFixedPackages(t *testing.T) {
	c := index(t, map[string]string{
		"/pypi/greenlet/2.0.2/json": `{"info":{"requires_python":">=2.7,!=3.0.*"},"urls":[` +
			`{"filename":"greenlet-2.0.2-cp310-cp310-manylinux_2_17_x86_64.whl"},` +
			`{"filename":"greenlet-2.0.2-cp311-cp311-musllinux_1_1_x86_64.whl"},` +
			`{"filename":"greenlet-2.0.2-cp313-cp313-win_amd64.whl"},{"filename":"greenlet-2.0.2.tar.gz"}]}`,
		"/pypi/flask/2.3.2/json": `{"info":{"requires_python":">=3.8"},"urls":[` +
			`{"filename":"flask-2.3.2-py3-none-any.whl"}]}`,
		"/pypi/cryptography/41.0.4/json": `{"info":{},"urls":[` +
			`{"filename":"cryptography-41.0.4-cp37-abi3-manylinux_2_28_x86_64.whl"}]}`,
		"/pypi/old/1/json": `{"info":{"requires_python":"<3.11"},"urls":[{"filename":"old-1.tar.gz"}]}`,
	})
	versions := []string{"3.13", "3.12", "3.11", "3.10", "3.9"}
	pins := []pypi.Pin{{Name: "greenlet", Version: "2.0.2"}, {Name: "flask", Version: "2.3.2"},
		{Name: "cryptography", Version: "41.0.4"}, {Name: "nowhere", Version: "1"}}

	best, misses, err := c.Python(t.Context(), pins, versions)
	require.NoError(t, err)
	assert.Equal(t, "3.11", best)
	assert.Zero(t, misses, "a package that is not there says nothing")

	best, _, err = c.Python(t.Context(), append(pins, pypi.Pin{Name: "old", Version: "1"}), versions)
	require.NoError(t, err)
	assert.Equal(t, "3.10", best)
}

// HU-EJE-02: a package is the one of a module only when its files have it.
func TestEJE02_PackageOfAModule(t *testing.T) {
	document := func(file string) string {
		return `{"info":{},"urls":[{"filename":"` + file + `","packagetype":"bdist_wheel","url":"INDEX/` + file +
			`","size":10}]}`
	}
	c := index(t, map[string]string{
		"/pypi/admin-honeypot/json":        document("a.whl"),
		"/a.whl":                           wheelOf(t, "something/__init__.py"),
		"/pypi/django-admin-honeypot/json": document("b.whl"),
		"/b.whl":                           wheelOf(t, "admin_honeypot/__init__.py", "admin_honeypot/urls.py"),
	})
	name, err := c.PackageOf(t.Context(), "admin-honeypot")
	require.NoError(t, err)
	assert.Equal(t, "django-admin-honeypot", name)
	name, err = c.PackageOf(t.Context(), "nothing_like_it")
	require.NoError(t, err)
	assert.Empty(t, name)
}
