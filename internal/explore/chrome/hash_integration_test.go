//go:build integration

package chrome_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/explore/chrome"
)

const hashPage = `<!doctype html><html lang="es"><title>Blog</title><nav><a href="#/posts">Entradas</a>
<a href="#top">Arriba</a></nav><main id="m"></main><script>
const show = () => { const p = location.hash.slice(1) || '/';
  if (p === '/admin') { location.hash = '#/'; return; }
  document.getElementById('m').innerHTML = p === '/posts' ? '<h1>Entradas</h1><a href="#/posts/7">Siete</a>'
    : p.startsWith('/posts/') ? '<form><label for="c">Comentario</label><input id="c" name="comment"></form>'
    : '<h1>Inicio</h1><a href="#/admin">Panel</a>'; };
addEventListener('hashchange', show); show();
</script>`

// CA-EXP-01.2: the pages of an application whose routes go after the "#" are pages of their own (super-blog).
func TestEXP01_2_RoutesAfterTheHash(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprint(w, hashPage)
	}))
	t.Cleanup(srv.Close)

	l := launch(t, srv, chrome.Options{})
	res, err := explore.New(explore.Deps{Browser: l}).Explore(context.Background(),
		explore.Input{BaseURL: l.BaseURL(), AnalysisKey: "k"})

	require.NoError(t, err)
	access := map[string]explore.Access{}
	for _, r := range res.Report.Routes {
		access[r.Route] = r.Access[explore.AnonymousRole]
	}
	assert.Equal(t, map[string]explore.Access{"/": explore.AccessAllowed, "/#/posts": explore.AccessAllowed,
		"/#/posts/{id}": explore.AccessAllowed, "/#/admin": explore.AccessDenied}, access)
	require.Len(t, res.Model.Entities.Fields, 1)
	assert.Equal(t, "comment", res.Model.Entities.Fields[0].Name)
}
