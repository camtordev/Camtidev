package main

import (
	"bufio"
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/camtidev/internal/model"
	"github.com/camtordev/camtidev/internal/model/modeltest"
)

func testEnv(vars map[string]string) (env, *bytes.Buffer, *bytes.Buffer) {
	out, errb := &bytes.Buffer{}, &bytes.Buffer{}
	return env{out: out, err: errb, lookup: func(k string) (string, bool) { v, ok := vars[k]; return v, ok }}, out, errb
}

func writeConfig(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "replica.yml")
	require.NoError(t, os.WriteFile(path, []byte(body), 0o600))
	return path
}

var linkRe = regexp.MustCompile(`(http://\S+/__camtidev/enter\?token=\S+)`)

func TestTokenCommands(t *testing.T) {
	cfg := writeConfig(t, "version: 1\npublic_url: http://replica.test/\n")
	e, out, errb := testEnv(nil)
	ctx := context.Background()
	require.Equal(t, 0, run(ctx, []string{"token", "create", "--config", cfg, "--name", "cliente-a"}, e), errb.String())
	assert.Regexp(t, `Token tok_\S+ creado\. Enlace: http://replica\.test/__camtidev/enter\?token=`, out.String())
	id := strings.Fields(out.String())[1]
	out.Reset()
	require.Equal(t, 0, run(ctx, []string{"token", "list", "--config", cfg}, e))
	assert.Contains(t, out.String(), id+"\tcliente-a\t")
	assert.Contains(t, out.String(), "active")
	out.Reset()
	require.Equal(t, 0, run(ctx, []string{"token", "revoke", "--config", cfg, id}, e))
	assert.Contains(t, out.String(), "revocado; 0 sesiones cerradas")
	assert.Equal(t, 1, run(ctx, []string{"token", "revoke", "--config", cfg, "tok_nope"}, e))
	assert.Equal(t, 1, run(ctx, []string{"token", "list"}, e), "--config is required")
	assert.FileExists(t, filepath.Join(filepath.Dir(cfg), "replica.db"))
}

// TestServeWithoutKey: without the API key the replica serves the app with the widget and the
// agent answers that it is not available; the key is read only from the named variable.
func TestServeWithoutKey(t *testing.T) {
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte("<html><head></head><body>app</body></html>"))
	}))
	defer up.Close()
	dir := t.TempDir()
	store, err := model.NewStore()
	require.NoError(t, err)
	require.NoError(t, store.Save(context.Background(), dir, modeltest.FLAR(t)))
	cfg := writeConfig(t, "version: 1\npublic_url: http://x\nrole: staff\nllm:\n  provider: anthropic\n  model: m\n"+
		"  api_key_env: CAMTIDEV_TEST_MISSING_KEY\n")
	e, out, errb := testEnv(nil)
	require.Equal(t, 0, run(context.Background(), []string{"token", "create", "--config", cfg}, e))
	secret := strings.TrimPrefix(linkRe.FindString(out.String()), "http://x/__camtidev/enter?token=")
	require.NotEmpty(t, secret)

	ctx, cancel := context.WithCancel(context.Background())
	addr := make(chan string, 1)
	e.ready = func(a string) { addr <- a }
	done := make(chan int, 1)
	go func() {
		done <- run(ctx, []string{"serve", "--model", dir, "--upstream", up.URL, "--listen", "127.0.0.1:0",
			"--config", cfg}, e)
	}()
	var base string
	select {
	case a := <-addr:
		base = "http://" + a
	case <-time.After(10 * time.Second):
		t.Fatal("server did not start: " + errb.String())
	}
	assert.Contains(t, errb.String(), "CAMTIDEV_TEST_MISSING_KEY", "the log names the missing variable")

	jar, _ := cookiejar.New(nil)
	c := &http.Client{Jar: jar}
	resp, err := c.Get(base + "/__camtidev/enter?token=" + secret)
	require.NoError(t, err)
	page, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	assert.Contains(t, string(page), "/__camtidev/widget.js")
	resp, err = c.Post(base+"/__camtidev/api/ask", "application/json", strings.NewReader(`{"text":"hola","path":"/"}`))
	require.NoError(t, err)
	var events []string
	sc := bufio.NewScanner(resp.Body)
	for sc.Scan() {
		events = append(events, sc.Text())
	}
	_ = resp.Body.Close()
	assert.Contains(t, strings.Join(events, "\n"), "no está disponible")
	cancel()
	assert.Equal(t, 0, <-done)
}

func TestServeRejectsBadInput(t *testing.T) {
	e, _, errb := testEnv(nil)
	cfg := writeConfig(t, "version: 1\n")
	assert.Equal(t, 1, run(context.Background(), []string{"serve", "--model", t.TempDir(), "--upstream", "ftp://x",
		"--config", cfg}, e))
	assert.Contains(t, errb.String(), "--upstream")
	assert.Equal(t, 1, run(context.Background(), []string{"serve", "--upstream", "http://x", "--config", cfg}, e))
	bad := writeConfig(t, "version: 1\nllm:\n  provider: anthropic\n  model: m\n  api_key: sk-1\n")
	assert.Equal(t, 1, run(context.Background(), []string{"token", "list", "--config", bad}, e), "secrets are rejected")
}
