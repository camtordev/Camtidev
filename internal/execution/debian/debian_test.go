package debian_test

import (
	"compress/gzip"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/execution/debian"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

type says string

func (s says) Run(context.Context, sandbox.Cmd) (string, error) { return string(s), nil }

const index = `usr/lib/x86_64-linux-gnu/libxcb.so.1                     libs/libxcb1
usr/lib/x86_64-linux-gnu/libGL.so.1                      libs/libgl1
usr/lib/x86_64-linux-gnu/libglib-2.0.so.0                libs/libglib2.0-0t64,debug/libglib2.0-0t64-hardened
usr/lib/x86_64-linux-gnu/samba/libxcb.so.1               net/other
usr/share/doc/libxcb.so.1                                doc/more
`

// HU-EJE-02: the packages of the libraries that an image lacks come from the image and from the index of Debian.
func TestEJE02_PackagesOfTheLibrariesThatAreMissing(t *testing.T) {
	asked := ""
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = r.URL.Path
		z := gzip.NewWriter(w)
		_, _ = z.Write([]byte(index))
		_ = z.Close()
	}))
	defer server.Close()

	image := says("system debian trixie amd64\n\tlibxcb.so.1 => not found\n\tlibglib-2.0.so.0 => not found\n" +
		"\tlibnone.so.3 => not found\n")
	got, err := debian.New(image, server.URL).Packages(t.Context(), "app", "libGL.so.1")
	require.NoError(t, err)
	assert.Equal(t, []string{"libgl1", "libglib2.0-0t64", "libxcb1"}, got)
	assert.Equal(t, "/debian/dists/trixie/main/Contents-amd64.gz", asked)

	asked = ""
	got, err = debian.New(says("system alpine  x86_64\n"), server.URL).Packages(t.Context(), "app", "libGL.so.1")
	require.NoError(t, err)
	assert.Empty(t, got)
	assert.Empty(t, asked, "the index is only of Debian")
}
