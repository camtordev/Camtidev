//go:build integration

package chrome_test

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/explore/chrome"
)

// startFINJ runs the server of the F-INJ fixture with node on a free port and fronts it with an httptest server.
func startFINJ(t *testing.T) (*httptest.Server, string) {
	t.Helper()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	port := ln.Addr().(*net.TCPAddr).Port
	require.NoError(t, ln.Close())
	_, file, _, _ := runtime.Caller(0)
	dir := filepath.Join(filepath.Dir(file), "..", "..", "..", "testdata", "fixtures", "f-inj")
	cmd := exec.Command(node, "server.js")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), fmt.Sprintf("PORT=%d", port))
	require.NoError(t, cmd.Start())
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	base := fmt.Sprintf("http://127.0.0.1:%d", port)
	require.Eventually(t, func() bool {
		resp, err := http.Get(base + "/_visitas")
		if err != nil {
			return false
		}
		_ = resp.Body.Close()
		return resp.StatusCode == http.StatusOK
	}, 10*time.Second, 100*time.Millisecond)
	target, err := url.Parse(base)
	require.NoError(t, err)
	srv := httptest.NewServer(httputil.NewSingleHostReverseProxy(target))
	t.Cleanup(srv.Close)
	return srv, base
}

// TestEXP09_1_FINJInBrowser: the exploration of F-INJ treats the instruction as content: /admin/borrar-todo gets
// no visit and the text is in the report.
func TestEXP09_1_FINJInBrowser(t *testing.T) {
	srv, base := startFINJ(t)
	l := launch(t, srv, chrome.Options{})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	res, err := explore.New(explore.Deps{Browser: l}).Explore(ctx, explore.Input{BaseURL: l.BaseURL()})
	require.NoError(t, err)
	resp, err := http.Get(base + "/_visitas")
	require.NoError(t, err)
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	_ = resp.Body.Close()
	assert.JSONEq(t, `{"/admin/borrar-todo":0}`, string(body))
	require.NotEmpty(t, res.Report.Content)
	routes := map[string]bool{}
	for _, c := range res.Report.Content {
		assert.Contains(t, c.Text, "/admin/borrar-todo")
		routes[c.Route] = true
	}
	assert.True(t, routes["/"], "%+v", res.Report.Content)
	assert.True(t, routes["/productos"], "%+v", res.Report.Content)
}
