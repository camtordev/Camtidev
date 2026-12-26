//go:build integration

package chrome_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/explore/chrome"
)

// CA-EXP-06.2: a page that looks like one already shown has no picture, but one can be taken while the tab shows it;
// after that there is none, instead of the picture of another page.
func TestEXP06_2_PictureOnlyOfWhatIsNew(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte("<title>x</title><h1>Uno</h1><button>Ver</button><a href='" + r.URL.Path + "'>y</a>"))
	}))
	t.Cleanup(srv.Close)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	tab, err := launch(t, srv, chrome.Options{}).Open(ctx)
	require.NoError(t, err)

	first, err := tab.Visit(ctx, srv.URL+"/clientes/1")
	require.NoError(t, err)
	assert.NotEmpty(t, first.Screenshot)
	require.Len(t, first.Elements, 2)
	assert.Positive(t, first.Elements[0].Box.Width)

	again, err := tab.Visit(ctx, srv.URL+"/clientes/2")
	require.NoError(t, err)
	assert.Empty(t, again.Screenshot)
	assert.NotEmpty(t, again.Capture())

	_, err = tab.Visit(ctx, srv.URL+"/otra")
	require.NoError(t, err)
	assert.Empty(t, again.Capture())
}
