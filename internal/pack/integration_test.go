//go:build integration

package pack_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/camtordev/bunji/internal/manifest"
	"github.com/camtordev/bunji/internal/model"
	"github.com/camtordev/bunji/internal/model/modeltest"
	"github.com/camtordev/bunji/internal/pack"
)

// Images already used by the sandbox, pinned by digest.
const (
	itPostgres = "postgres:17-alpine@sha256:266d3c257594e195b309ae9d1805e54c788f1d7b375f56bf6c367aac6c917e7b"
	itNginx    = "nginx@sha256:65645c7bb6a0661892a8b03b89d0743208a18dd2f3f17a54ef4b76fb8e2f2a10"
	itReplica  = "bunji-replica:itest"
)

// runCompose stands for the compose that the sandbox leaves running: a database and a web entry point.
const runCompose = `services:
  db:
    image: ` + itPostgres + `
    environment:
      POSTGRES_PASSWORD: bunji
      POSTGRES_DB: app
    labels:
      bunji.run: itest
    healthcheck:
      test: ["CMD", "pg_isready", "-U", "postgres"]
      interval: 1s
      retries: 60
  web:
    image: ` + itNginx + `
    ports:
      - 127.0.0.1::80
    volumes:
      - ./site:/usr/share/nginx/html:ro
    labels:
      bunji.run: itest
    depends_on:
      db:
        condition: service_healthy
`

func docker(t *testing.T, args ...string) string {
	t.Helper()
	out, err := exec.Command("docker", args...).CombinedOutput()
	if err != nil {
		t.Fatalf("docker %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return string(out)
}

// startRun starts the system of a fake run and returns its source for the packager.
func startRun(t *testing.T) pack.Source {
	t.Helper()
	dir := t.TempDir()
	site := filepath.Join(dir, "site")
	must(t, os.MkdirAll(site, 0o750))
	must(t, os.WriteFile(filepath.Join(site, "index.html"), []byte("<h1>Lista de usuarios</h1>"), 0o600))
	// nginx reads the site as its own user, as a run of the sandbox leaves it.
	must(t, os.Chmod(site, 0o755))
	must(t, os.Chmod(filepath.Join(site, "index.html"), 0o644))
	must(t, os.WriteFile(filepath.Join(dir, "compose.yml"), []byte(runCompose), 0o600))
	must(t, os.WriteFile(filepath.Join(dir, "recipe.yml"), []byte("version: 1\nmethod: railpack\n"), 0o600))
	project := fmt.Sprintf("bunji-pack-it-%d", time.Now().UnixNano())
	file := filepath.Join(dir, "compose.yml")
	t.Cleanup(func() { _ = exec.Command("docker", "compose", "-p", project, "-f", file, "down", "-v").Run() })
	docker(t, "compose", "-p", project, "-f", file, "up", "-d", "--wait")
	docker(t, "compose", "-p", project, "-f", file, "exec", "-T", "db", "psql", "-U", "postgres", "-d", "app", "-c",
		"CREATE TABLE users (name text); INSERT INTO users VALUES ('Ana Pérez');")
	published := filepath.Join(dir, "published")
	store, err := model.NewStore()
	must(t, err)
	must(t, store.Save(context.Background(), published, modeltest.FLAR(t)))
	return pack.Source{ProjectSHA: strings.Repeat("c", 40), ToolVersion: "it",
		ComposeProject: project, ComposeFile: file, ProjectDir: dir,
		Database:     &pack.Database{Service: "db", Engine: "postgresql"},
		PublishedDir: published, RecipeFile: filepath.Join(dir, "recipe.yml"), ReplicaImage: itReplica,
		KeyEnv: []string{"ANTHROPIC_API_KEY"}}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// buildReplica builds the bunji-replica image from the current code.
func buildReplica(t *testing.T) {
	t.Helper()
	_, file, _, _ := runtime.Caller(0)
	bin := filepath.Join(t.TempDir(), "bunji-replica")
	build := exec.Command("go", "build", "-o", bin, "./cmd/bunji-replica")
	build.Dir = filepath.Join(filepath.Dir(file), "..", "..")
	build.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build bunji-replica: %v\n%s", err, out)
	}
	must(t, pack.ExecDocker{}.BuildReplica(context.Background(), bin, itReplica))
}

func freePort(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	must(t, err)
	defer func() { _ = l.Close() }()
	return l.Addr().(*net.TCPAddr).Port
}

func makeRealPackage(t *testing.T, port int) string {
	t.Helper()
	src := startRun(t)
	src.Deploy = []byte(fmt.Sprintf("version: 1\nport: %d\npublic_url: http://localhost:%d\n", port, port))
	out := filepath.Join(t.TempDir(), "pkg")
	m, err := pack.Package(context.Background(), src, out, pack.ExecDocker{})
	if err != nil {
		t.Fatalf("package: %v", err)
	}
	if len(m.Components) != len(manifest.Required) {
		t.Fatalf("components = %d", len(m.Components))
	}
	dump, err := os.ReadFile(filepath.Join(out, "data", "bunji.sql"))
	must(t, err)
	if !strings.Contains(string(dump), "Ana Pérez") {
		t.Fatalf("the data template lacks the seeded row:\n%.400s", dump)
	}
	return out
}

func downDeployment(t *testing.T, root string) {
	t.Helper()
	t.Cleanup(func() {
		_ = exec.Command("docker", "compose", "-p", pack.ProjectNameOf(root), "down", "-v").Run()
	})
}

// T-EMP-01.1 (with a synthetic system; F-LAR cannot be built here, BL-001), T-EMP-02.1 and T-EMP-02.2: one
// command starts the replica in front of the packaged system, checks its health and prints the link.
func TestEMP02_DeployAPackageWithDocker(t *testing.T) {
	buildReplica(t)
	port := freePort(t)
	pkg := makeRealPackage(t, port)
	root := t.TempDir()
	downDeployment(t, root)
	d, err := pack.Deploy(context.Background(), pack.DeployOptions{Package: pkg, Root: root}, pack.ExecDocker{})
	if err != nil {
		t.Fatalf("deploy: %v", err)
	}
	if !strings.Contains(d.Token, fmt.Sprintf("http://localhost:%d/__bunji/enter?token=", port)) {
		t.Fatalf("token output = %q", d.Token)
	}
	resp, err := http.Get(fmt.Sprintf("http://127.0.0.1:%d/__bunji/health", port))
	must(t, err)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("health = %d", resp.StatusCode)
	}
	if page := enter(t, d.Token); !strings.Contains(page, "Lista de usuarios") {
		t.Fatalf("the replica does not show the packaged system:\n%.300s", page)
	}
}

// enter follows the access link of the token output and returns the first page of the replica.
func enter(t *testing.T, tokenOutput string) string {
	t.Helper()
	start := strings.Index(tokenOutput, "http://")
	if start < 0 {
		t.Fatalf("no link in %q", tokenOutput)
	}
	link := strings.Fields(tokenOutput[start:])[0]
	jar, err := cookiejar.New(nil)
	must(t, err)
	resp, err := (&http.Client{Jar: jar, Timeout: 10 * time.Second}).Get(link)
	must(t, err)
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	must(t, err)
	return string(body)
}

// T-EMP-01.3: a byte changed in the model of the package stops the deployment; nothing starts.
func TestEMP01_3_AlteredPackageIsRefused(t *testing.T) {
	buildReplica(t)
	pkg := makeRealPackage(t, freePort(t))
	path := filepath.Join(pkg, "model", model.ManifestFileName)
	data, err := os.ReadFile(path)
	must(t, err)
	must(t, os.WriteFile(path, append(data, ' '), 0o600))
	root := t.TempDir()
	downDeployment(t, root)
	_, err = pack.Deploy(context.Background(), pack.DeployOptions{Package: pkg, Root: root}, pack.ExecDocker{})
	if !errors.Is(err, manifest.ErrIntegrity) {
		t.Fatalf("err = %v, want ErrIntegrity", err)
	}
	filter := "label=com.docker.compose.project=" + pack.ProjectNameOf(root)
	if out := docker(t, "ps", "-q", "--filter", filter); strings.TrimSpace(out) != "" {
		t.Fatalf("containers started: %s", out)
	}
}

// T-EMP-02.3: a busy port names the component and the port, starts nothing and keeps a log.
func TestEMP02_3_BusyPort(t *testing.T) {
	buildReplica(t)
	l, err := net.Listen("tcp", ":0")
	must(t, err)
	defer func() { _ = l.Close() }()
	port := l.Addr().(*net.TCPAddr).Port
	pkg := makeRealPackage(t, port)
	root := t.TempDir()
	downDeployment(t, root)
	_, err = pack.Deploy(context.Background(), pack.DeployOptions{Package: pkg, Root: root}, pack.ExecDocker{})
	if !errors.Is(err, pack.ErrPortBusy) || !strings.Contains(err.Error(), "bunji-replica") ||
		!strings.Contains(err.Error(), fmt.Sprint(port)) {
		t.Fatalf("err = %v", err)
	}
	logs, _ := filepath.Glob(filepath.Join(root, "logs", "*", "deploy.log"))
	if len(logs) != 1 {
		t.Fatalf("logs = %v", logs)
	}
}

// T-EMP-05.1 and T-EMP-05.2 with Docker (the acceptance versions need F-LAR, BL-001): v2 replaces v1 on the port
// of deploy.yml, and a rollback brings v1 back.
func TestEMP05_UpgradeAndRollbackWithDocker(t *testing.T) {
	buildReplica(t)
	port := freePort(t)
	v1pkg := makeRealPackage(t, port)
	src := startRun(t)
	src.ProjectSHA = strings.Repeat("d", 40)
	src.Deploy = []byte("version: 1\n")
	v2pkg := filepath.Join(t.TempDir(), "pkg2")
	if _, err := pack.Package(context.Background(), src, v2pkg, pack.ExecDocker{}); err != nil {
		t.Fatalf("package v2: %v", err)
	}
	root := t.TempDir()
	downDeployment(t, root)
	ctx := context.Background()
	v1, err := pack.Deploy(ctx, pack.DeployOptions{Package: v1pkg, Root: root}, pack.ExecDocker{})
	must(t, err)
	v2, err := pack.Deploy(ctx, pack.DeployOptions{Package: v2pkg, Root: root}, pack.ExecDocker{})
	must(t, err)
	if v2.Port != port || v2.Previous != v1.Version {
		t.Fatalf("v2 = %+v, want port %d after %s", v2, port, v1.Version)
	}
	assertActive(t, root, port, v2.Version)
	back, err := pack.Deploy(ctx, pack.DeployOptions{Root: root, Rollback: v1.Version}, pack.ExecDocker{})
	must(t, err)
	if back.Version != v1.Version {
		t.Fatalf("rollback = %+v", back)
	}
	assertActive(t, root, port, v1.Version)
}

// assertActive checks that the replica answers on port and runs the package of version.
func assertActive(t *testing.T, root string, port int, version string) {
	t.Helper()
	resp, err := http.Get(fmt.Sprintf("http://127.0.0.1:%d/__bunji/health", port))
	must(t, err)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("health = %d", resp.StatusCode)
	}
	out := docker(t, "ps", "--filter", "label=com.docker.compose.project="+pack.ProjectNameOf(root),
		"--filter", "label=com.docker.compose.service="+pack.ReplicaService,
		"--format", `{{.Label "com.docker.compose.project.working_dir"}}`)
	if !strings.Contains(out, version) {
		t.Fatalf("active replica runs %q, want version %s", out, version)
	}
}
