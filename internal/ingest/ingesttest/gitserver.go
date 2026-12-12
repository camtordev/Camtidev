package ingesttest

import (
	"net/http"
	"net/http/cgi"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// GitServer serves git repositories over HTTP with `git http-backend`, on 127.0.0.1, for the tests of remote
// projects. It needs no network. With Auth set, every request needs that login (the F-PRV private repository).
type GitServer struct {
	// URL is the base URL of the server, without credentials.
	URL  string
	root string
	srv  *httptest.Server
}

// Auth is a basic-authentication login.
type Auth struct{ User, Password string }

// NewGitServer starts the server and stops it at the end of the test. It skips the test when git has no
// http-backend.
func NewGitServer(t testing.TB, auth *Auth) *GitServer {
	t.Helper()
	Isolate(t)
	backend := httpBackend(t)
	s := &GitServer{root: t.TempDir()}
	handler := &cgi.Handler{
		Path:       backend,
		Env:        []string{"GIT_PROJECT_ROOT=" + s.root, "GIT_HTTP_EXPORT_ALL=1"},
		InheritEnv: []string{"PATH", "GIT_CONFIG_GLOBAL", "GIT_CONFIG_NOSYSTEM", "HOME"},
	}
	var h http.Handler = handler
	if auth != nil {
		h = requireAuth(handler, *auth)
	}
	s.srv = httptest.NewServer(h)
	t.Cleanup(s.srv.Close)
	s.URL = s.srv.URL
	return s
}

// AddRepo publishes a copy of the repository under name and returns its URL. Later commits of src are
// published again with another call.
func (s *GitServer) AddRepo(t testing.TB, name string, src *Repo) string {
	t.Helper()
	dir := filepath.Join(s.root, name+".git")
	if err := os.RemoveAll(dir); err != nil {
		t.Fatalf("reset %s: %v", name, err)
	}
	out, err := exec.Command("git", "clone", "--quiet", "--bare", src.Dir, dir).CombinedOutput()
	if err != nil {
		t.Fatalf("publish %s: %v: %s", name, err, out)
	}
	return s.URL + "/" + name + ".git"
}

// Close stops the server before the end of the test.
func (s *GitServer) Close() { s.srv.Close() }

func httpBackend(t testing.TB) string {
	t.Helper()
	out, err := exec.Command("git", "--exec-path").Output()
	if err != nil {
		t.Skipf("git --exec-path: %v", err)
	}
	path := filepath.Join(strings.TrimSpace(string(out)), "git-http-backend")
	if _, err := os.Stat(path); err != nil {
		t.Skipf("git http-backend is not installed: %v", err)
	}
	return path
}

func requireAuth(next http.Handler, want Auth) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, pass, ok := r.BasicAuth()
		if !ok || user != want.User || pass != want.Password {
			w.Header().Set("WWW-Authenticate", `Basic realm="git"`)
			http.Error(w, "authentication required", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}
