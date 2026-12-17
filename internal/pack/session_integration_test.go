//go:build integration

package pack_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/camtordev/bunji/internal/model"
	"github.com/camtordev/bunji/internal/model/modeltest"
	"github.com/camtordev/bunji/internal/pack"
	"github.com/camtordev/bunji/internal/replica"
)

const itSessionApp = "bunji-sessionapp:itest"

// sessionCompose is a run with an application that keeps notes in its database, on an internal network.
const sessionCompose = `services:
  db:
    image: ` + itPostgres + `
    environment:
      POSTGRES_USER: sandbox
      POSTGRES_PASSWORD: sandbox
      POSTGRES_DB: app
    healthcheck:
      test: ["CMD", "pg_isready", "-U", "sandbox", "-d", "app"]
      interval: 1s
      retries: 60
    networks:
      sandbox: null
  web:
    image: ` + itSessionApp + `
    environment:
      DATABASE_URL: postgresql://sandbox:sandbox@db:5432/app
      DB_DATABASE: app
    ports:
      - 127.0.0.1::8080
    depends_on:
      db:
        condition: service_healthy
    networks:
      sandbox: null
      edge: null
networks:
  sandbox:
    internal: true
  edge: {}
`

// buildSessionApp builds the image of testdata/sessionapp on top of the PostgreSQL image, for its psql.
func buildSessionApp(t *testing.T) {
	t.Helper()
	_, file, _, _ := runtime.Caller(0)
	dir := t.TempDir()
	build := exec.Command("go", "build", "-o", filepath.Join(dir, "sessionapp"), "./testdata/sessionapp")
	build.Dir = filepath.Dir(file)
	build.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build sessionapp: %v\n%s", err, out)
	}
	dockerfile := "FROM " + itPostgres + "\nCOPY sessionapp /sessionapp\nENTRYPOINT [\"/sessionapp\"]\n"
	must(t, os.WriteFile(filepath.Join(dir, "Dockerfile"), []byte(dockerfile), 0o600))
	docker(t, "build", "-q", "-t", itSessionApp, dir)
}

func startSessionRun(t *testing.T, port int) pack.Source {
	t.Helper()
	dir := t.TempDir()
	file := filepath.Join(dir, "compose.yml")
	must(t, os.WriteFile(file, []byte(sessionCompose), 0o600))
	must(t, os.WriteFile(filepath.Join(dir, "recipe.yml"), []byte("version: 1\nmethod: railpack\n"), 0o600))
	project := fmt.Sprintf("bunji-sess-it-%d", time.Now().UnixNano())
	t.Cleanup(func() { _ = exec.Command("docker", "compose", "-p", project, "-f", file, "down", "-v").Run() })
	docker(t, "compose", "-p", project, "-f", file, "up", "-d", "--wait")
	docker(t, "compose", "-p", project, "-f", file, "exec", "-T", "db", "psql", "-U", "sandbox", "-d", "app", "-c",
		"CREATE TABLE notes (id serial PRIMARY KEY, text text); "+
			"INSERT INTO notes (text) VALUES ('Nota de la plantilla');")
	published := filepath.Join(dir, "published")
	store, err := model.NewStore()
	must(t, err)
	must(t, store.Save(context.Background(), published, modeltest.FLAR(t)))
	return pack.Source{ProjectSHA: strings.Repeat("e", 40), ToolVersion: "it",
		ComposeProject: project, ComposeFile: file, ProjectDir: dir,
		Database:     &pack.Database{Service: "db", Engine: "postgresql"},
		PublishedDir: published, RecipeFile: filepath.Join(dir, "recipe.yml"), ReplicaImage: itReplica,
		Deploy: []byte(fmt.Sprintf("version: 1\nport: %d\npublic_url: http://localhost:%d\nidle_timeout: 10m\n",
			port, port)),
		Sessions: &pack.Sessions{SocketProxyImage: pack.SocketProxyImage, DefaultRole: "admin",
			Roles:  []replica.RoleLogin{{Name: "admin", Login: "ana@demo.test", Password: "secreta"}},
			DBName: "app", DBUser: "sandbox", DBPassword: "sandbox", DBPort: 5432}}
}

// visitor is a browser of the replica with its own cookies.
type visitor struct {
	t    *testing.T
	base string
	c    *http.Client
	// logs returns the logs of the replica, shown when a session fails.
	logs func() string
}

func newVisitor(t *testing.T, tokenOutput string) *visitor {
	t.Helper()
	start := strings.Index(tokenOutput, "http://")
	link := strings.Fields(tokenOutput[start:])[0]
	jar, err := cookiejar.New(nil)
	must(t, err)
	v := &visitor{t: t, c: &http.Client{Jar: jar, Timeout: 30 * time.Second}}
	u, err := url.Parse(link)
	must(t, err)
	v.base = u.Scheme + "://" + u.Host
	v.get(link)
	return v
}

func (v *visitor) get(u string) string {
	v.t.Helper()
	if strings.HasPrefix(u, "/") {
		u = v.base + u
	}
	resp, err := v.c.Get(u)
	must(v.t, err)
	defer func() { _ = resp.Body.Close() }()
	b, err := io.ReadAll(resp.Body)
	must(v.t, err)
	return string(b)
}

// ready waits until the session of the visitor is ready and returns how long it took.
func (v *visitor) ready() time.Duration {
	v.t.Helper()
	start := time.Now()
	for time.Since(start) < 3*time.Minute {
		var st struct {
			State string `json:"state"`
		}
		must(v.t, json.Unmarshal([]byte(v.get(replica.SessionStatusPath)), &st))
		switch st.State {
		case "ready":
			return time.Since(start)
		case "failed":
			v.t.Fatalf("session failed:\n%s", v.logs())
		}
		time.Sleep(500 * time.Millisecond)
	}
	v.t.Fatal("the session was not ready after 3 minutes")
	return 0
}

func (v *visitor) post(path string, form url.Values) {
	v.t.Helper()
	resp, err := v.c.PostForm(v.base+path, form)
	must(v.t, err)
	_ = resp.Body.Close()
}

func containerOf(t *testing.T, root, service string) string {
	t.Helper()
	out := docker(t, "ps", "-q", "--filter", "label=com.docker.compose.project="+pack.ProjectNameOf(root),
		"--filter", "label=com.docker.compose.service="+service)
	return strings.TrimSpace(out)
}

func sessionContainers(t *testing.T) []string {
	t.Helper()
	return strings.Fields(docker(t, "ps", "-q", "--filter", "name=^"+replica.SessionPrefix))
}

// T-REP-01.1, T-REP-02.1, T-REP-02.2, T-REP-03.1, T-REP-06.3, T-REP-11.1, T-REP-11.2 and T-REP-11.4 with Docker and a
// synthetic system (F-LAR cannot be built here, BL-001): each visitor gets its own hardened container and its
// own database, logged in with the default role; what one writes the other never sees; a reset starts over
// from the template; the replica reaches Docker only through the guard and the socket proxy.
func TestREP_SessionsWithDocker(t *testing.T) {
	buildReplica(t)
	buildSessionApp(t)
	port := freePort(t)
	src := startSessionRun(t, port)
	pkg := filepath.Join(t.TempDir(), "pkg")
	_, err := pack.Package(context.Background(), src, pkg, pack.ExecDocker{})
	must(t, err)
	root := t.TempDir()
	downDeployment(t, root)
	t.Cleanup(func() {
		for _, id := range sessionContainers(t) {
			_ = exec.Command("docker", "rm", "-f", "-v", id).Run()
		}
	})
	d, err := pack.Deploy(context.Background(), pack.DeployOptions{Package: pkg, Root: root}, pack.ExecDocker{})
	if err != nil {
		out, _ := exec.Command("docker", "logs", containerOf(t, root, pack.ReplicaService)).CombinedOutput()
		t.Fatalf("deploy: %v\n%s", err, out)
	}
	a, b := newVisitor(t, d.Token), newVisitor(t, d.Token)
	logs := func() string {
		replica := containerOf(t, root, pack.ReplicaService)
		out, _ := exec.Command("docker", "logs", "--tail", "30", replica).CombinedOutput()
		return string(out)
	}
	a.logs, b.logs = logs, logs
	t.Logf("preparation: %v and %v", a.ready(), b.ready())
	assertIsolated(t, a, b)
	ids := sessionContainers(t)
	if len(ids) != 2 {
		t.Fatalf("session containers = %v", ids)
	}
	assertHardened(t, ids[0])
	assertNoEgress(t, ids[0])
	assertGuarded(t, root)
	if out := docker(t, "port", containerOf(t, root, pack.SocketProxyService)); strings.TrimSpace(out) != "" {
		t.Fatalf("the socket proxy publishes ports: %s", out)
	}
	assertResetDropsTheClone(t, root, a)
}

// assertIsolated checks that each visitor sees the template, its own notes and its own uploads only.
func assertIsolated(t *testing.T, a, b *visitor) {
	t.Helper()
	pageA := a.get("/")
	if !strings.Contains(pageA, "Nota de la plantilla") || !strings.Contains(pageA, "ana@demo.test") {
		t.Fatalf("session A does not show the template data logged in:\n%.400s", pageA)
	}
	a.post("/notes", url.Values{"text": {"solo de A"}})
	if !strings.Contains(a.get("/"), "solo de A") {
		t.Fatal("A does not see its own note")
	}
	if pageB := b.get("/"); strings.Contains(pageB, "solo de A") || !strings.Contains(pageB, "Nota de la plantilla") {
		t.Fatalf("B sees the data of A or lacks the template:\n%.400s", pageB)
	}
	a.post("/files", url.Values{"name": {"doc.txt"}, "content": {"archivo de A"}})
	b.post("/files", url.Values{"name": {"doc.txt"}, "content": {"archivo de B"}})
	fa, fb := a.get("/files?name=doc.txt"), b.get("/files?name=doc.txt")
	if fa != "archivo de A" || fb != "archivo de B" {
		t.Fatalf("uploaded files are shared: A=%q B=%q", fa, fb)
	}
}

// assertResetDropsTheClone resets the session of a: it starts over from the template and the database of the
// closed session is gone.
func assertResetDropsTheClone(t *testing.T, root string, a *visitor) {
	t.Helper()
	before := sessionDatabases(t, root)
	a.post(replica.SessionResetPath, nil)
	a.ready()
	if strings.Contains(a.get("/"), "solo de A") {
		t.Fatal("after the reset A still sees its note")
	}
	after := sessionDatabases(t, root)
	if len(before) != 2 || len(after) != 2 || before[0] == after[0] && before[1] == after[1] {
		t.Fatalf("the database of the closed session is still there: before %v, after %v", before, after)
	}
}

// sessionDatabases lists the databases of the sessions (clones named s_...).
func sessionDatabases(t *testing.T, root string) []string {
	t.Helper()
	db := containerOf(t, root, "db")
	out := docker(t, "exec", db, "psql", "-U", "sandbox", "-d", "postgres", "-tA", "-c",
		"SELECT datname FROM pg_database WHERE datname LIKE 's\\_%' ORDER BY 1")
	return strings.Fields(out)
}

func assertHardened(t *testing.T, id string) {
	t.Helper()
	var info []struct {
		HostConfig struct {
			Privileged  bool
			CapDrop     []string
			SecurityOpt []string
			Memory      int64
			NanoCpus    int64
			PidsLimit   *int64
			NetworkMode string
			Binds       []string
		}
	}
	must(t, json.Unmarshal([]byte(docker(t, "inspect", id)), &info))
	h := info[0].HostConfig
	if h.Privileged || len(h.Binds) > 0 || len(h.CapDrop) != 1 || h.CapDrop[0] != "ALL" || h.Memory == 0 ||
		h.NanoCpus == 0 || h.PidsLimit == nil ||
		!strings.Contains(strings.Join(h.SecurityOpt, ","), "no-new-privileges") {
		t.Fatalf("session container is not hardened: %+v", h)
	}
	if !strings.HasSuffix(h.NetworkMode, "_sandbox") {
		t.Fatalf("network = %s", h.NetworkMode)
	}
}

func assertNoEgress(t *testing.T, id string) {
	t.Helper()
	out, _ := exec.Command("docker", "exec", id, "sh", "-c",
		"nc -w 3 1.1.1.1 80 </dev/null >/dev/null 2>&1 && echo OUT || echo NONE").CombinedOutput()
	if !strings.Contains(string(out), "NONE") {
		t.Fatalf("a session container reaches the internet: %s", out)
	}
}

// assertGuarded runs the calls of an attacker inside the replica container: the guard refuses them and the
// socket proxy is not even reachable.
func assertGuarded(t *testing.T, root string) {
	t.Helper()
	rep := containerOf(t, root, pack.ReplicaService)
	guard := "http://" + pack.GuardService + ":" + pack.GuardPort
	for name, script := range map[string]string{
		"privileged": `wget -q -O- --header=Content-Type:application/json ` +
			`--post-data='{"Image":"alpine","HostConfig":{"Privileged":true,"Binds":["/:/host"]}}' ` +
			`'` + guard + `/v1.44/containers/create?name=bunji-s-evil'`,
		"images":       `wget -q -O- ` + guard + `/v1.44/images/json`,
		"socket proxy": `wget -q -T 3 -O- http://` + pack.SocketProxyService + `:2375/v1.44/_ping`,
	} {
		out, err := exec.Command("docker", "exec", rep, "sh", "-c", script).CombinedOutput()
		if err == nil {
			t.Fatalf("%s: the call got through: %s", name, out)
		}
		if name != "socket proxy" && !strings.Contains(string(out), "403") {
			t.Fatalf("%s: want 403, got %s", name, out)
		}
	}
}

// T-REP-11.3 without runsc (this server has only runc; the case with runsc cannot run here): gVisor
// configured but missing stops the deployment with a clear message.
func TestREP11_3_GVisorMissingStopsTheDeployment(t *testing.T) {
	buildReplica(t)
	buildSessionApp(t)
	port := freePort(t)
	src := startSessionRun(t, port)
	src.Deploy = append(src.Deploy, []byte("gvisor: true\n")...)
	pkg := filepath.Join(t.TempDir(), "pkg")
	_, err := pack.Package(context.Background(), src, pkg, pack.ExecDocker{})
	must(t, err)
	root := t.TempDir()
	downDeployment(t, root)
	_, err = pack.Deploy(context.Background(), pack.DeployOptions{Package: pkg, Root: root,
		Wait: 40 * time.Second}, pack.ExecDocker{})
	if err == nil {
		t.Fatal("the deployment started without runsc")
	}
	logs, _ := filepath.Glob(filepath.Join(root, "logs", "*", "*"))
	var all strings.Builder
	for _, l := range logs {
		b, _ := os.ReadFile(l)
		all.Write(b)
	}
	if !strings.Contains(all.String(), "runsc") || len(sessionContainers(t)) != 0 {
		t.Fatalf("no clear message about runsc in the logs:\n%.2000s", all.String())
	}
}
