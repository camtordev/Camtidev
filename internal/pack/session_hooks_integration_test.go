//go:build integration

package pack_test

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/camtordev/bunji/internal/execution/executiontest"
	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
	"github.com/camtordev/bunji/internal/model"
	"github.com/camtordev/bunji/internal/model/modeltest"
	"github.com/camtordev/bunji/internal/pack"
)

// hookApp is an application of testdata/hookapp with the address of its database written in the code, and how the
// sandbox runs it.
type hookApp struct {
	name, language, engine, file string
	// base, install and command make its image.
	base, install, command string
	port                   int
	// hook is the file of the sandbox that sends its connections to the database of the run, and env loads it.
	hook string
	env  map[string]string
	// client runs a SQL sentence in the database service.
	client []string
}

var hookApps = []hookApp{
	{name: "node", language: "javascript", engine: sandbox.EngineMySQL, file: "server.js",
		base:    "node:22-slim@sha256:c88745c2d38bc82ba20d2bdfdb18423b1d2b8968dbcfc6dbae140044ed14b31e",
		install: "npm install --no-audit --no-fund mysql2@3.11.5", command: `["node", "server.js"]`, port: 3000,
		hook: "sql-redirect.cjs", env: map[string]string{"NODE_OPTIONS": "--require /etc/bunji/sql-redirect.cjs",
			"BUNJI_SQL_URL": "mysql://sandbox:sandbox@db:3306/app"},
		client: []string{"mysql", "-uroot", "-psandbox", "app", "-e"}},
	{name: "python", language: "python", engine: sandbox.EnginePostgres, file: "app.py",
		base:    "python:3.12-alpine@sha256:3ed2b2d6f92e4b4fce1ae0ea0e6759f05799626387ec288962e947565ab7d3dc",
		install: "pip install --no-cache-dir psycopg2-binary==2.9.10", command: `["python", "app.py"]`, port: 5000,
		hook: "sql_redirect.py", env: map[string]string{"PYTHONPATH": "/etc/bunji/python",
			"BUNJI_SQL_URL": "postgresql://sandbox:sandbox@db:5432/app"},
		client: []string{"psql", "-U", "sandbox", "-d", "app", "-c"}},
}

// build builds the image of the application, through the proxy of the session when the tests have one, and returns
// its name.
func (a hookApp) build(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	source, err := os.ReadFile(filepath.Join("testdata", "hookapp", a.file))
	must(t, err)
	must(t, os.WriteFile(filepath.Join(dir, a.file), source, 0o600))
	install := a.install
	args := []string{"build", "-q", "-t", a.image()}
	if ca := os.Getenv(executiontest.EnvBuildCA); ca != "" {
		args = append(args, "--secret", "id=ca,src="+ca)
		install = "--mount=type=secret,id=ca NODE_EXTRA_CA_CERTS=/run/secrets/ca PIP_CERT=/run/secrets/ca " + install
	}
	if proxy := os.Getenv(executiontest.EnvBuildProxy); proxy != "" {
		args = append(args, "--build-arg", "HTTPS_PROXY="+proxy)
	}
	dockerfile := fmt.Sprintf("FROM %s\nWORKDIR /app\nRUN %s\nCOPY --chmod=644 %s .\nCMD %s\n", a.base, install, a.file,
		a.command)
	must(t, os.WriteFile(filepath.Join(dir, "Dockerfile"), []byte(dockerfile), 0o600))
	t.Cleanup(func() { _ = exec.Command("docker", "rmi", "-f", a.image()).Run() })
	docker(t, append(args, dir)...)
	return a.image()
}

func (a hookApp) image() string { return "bunji-hookapp-" + a.name + ":itest" }

// start runs the application with the compose file of the sandbox, as bunji generate leaves it, and returns the source
// of its package.
func (a hookApp) start(t *testing.T, port int) pack.Source {
	t.Helper()
	dir := t.TempDir()
	db, ok := sandbox.DatabaseService(a.engine)
	if !ok {
		t.Fatalf("no database service of %s", a.engine)
	}
	rc := recipe.Recipe{Services: []recipe.Service{db},
		Components: []recipe.Component{{Name: "app", Language: a.language, Image: a.build(t), Port: a.port}}}
	project := fmt.Sprintf("bunji-hook-it-%d", time.Now().UnixNano())
	compose, err := sandbox.RenderRecipe(project, project, rc, map[string]map[string]string{"app": a.env})
	must(t, err)
	hook, err := os.ReadFile(filepath.Join("..", "execution", "sandbox", a.hook))
	must(t, err)
	must(t, os.WriteFile(filepath.Join(dir, a.hook), hook, 0o600))
	must(t, os.Chmod(filepath.Join(dir, a.hook), 0o644))
	file := filepath.Join(dir, "compose.yml")
	must(t, os.WriteFile(file, compose, 0o600))
	must(t, os.WriteFile(filepath.Join(dir, "recipe.yml"), []byte("version: 1\nmethod: railpack\n"), 0o600))
	t.Cleanup(func() { _ = exec.Command("docker", "compose", "-p", project, "-f", file, "down", "-v").Run() })
	docker(t, "compose", "-p", project, "-f", file, "up", "-d", "--wait")
	docker(t, append([]string{"compose", "-p", project, "-f", file, "exec", "-T", "db"}, append(a.client,
		"CREATE TABLE notes (id serial PRIMARY KEY, text text); INSERT INTO notes (text) VALUES ('de la plantilla');",
	)...)...)
	published := filepath.Join(dir, "published")
	store, err := model.NewStore()
	must(t, err)
	must(t, store.Save(context.Background(), published, modeltest.FLAR(t)))
	return pack.Source{ProjectSHA: strings.Repeat("f", 40), ToolVersion: "it", ComposeProject: project,
		ComposeFile: file, ProjectDir: dir, Database: &pack.Database{Service: db.Name, Engine: db.Engine},
		PublishedDir: published, RecipeFile: filepath.Join(dir, "recipe.yml"), ReplicaImage: itReplica,
		Deploy: []byte(fmt.Sprintf("version: 1\nport: %d\npublic_url: http://localhost:%d\nidle_timeout: 10m\n",
			port, port)),
		Sessions: &pack.Sessions{SocketProxyImage: pack.SocketProxyImage, DBName: sandbox.DBName,
			DBUser: sandbox.DBUser, DBPassword: sandbox.DBPassword, DBPort: db.Port}}
}

// deployHookApp packages and deploys src, and returns the deployment and its root folder.
func deployHookApp(t *testing.T, src pack.Source) (pack.Deployment, string) {
	t.Helper()
	pkg := filepath.Join(t.TempDir(), "pkg")
	m, err := pack.Package(context.Background(), src, pkg, pack.ExecDocker{})
	must(t, err)
	if src.Sessions != nil {
		t.Cleanup(func() {
			for _, img := range m.Components[0].Images {
				if img.Service == "app" {
					_ = exec.Command("docker", "rmi", "-f", img.Ref).Run()
				}
			}
		})
	}
	root := t.TempDir()
	downDeployment(t, root)
	if src.Sessions != nil {
		t.Cleanup(func() { removeSessions(t, root) })
	}
	d, err := pack.Deploy(context.Background(), pack.DeployOptions{Package: pkg, Root: root}, pack.ExecDocker{})
	if err != nil {
		out, _ := exec.Command("docker", "logs", containerOf(t, root, pack.ReplicaService)).CombinedOutput()
		t.Fatalf("deploy: %v\n%s", err, out)
	}
	return d, root
}

// sessionsOf returns the session containers of the deployment at root: those of its network.
func sessionsOf(t *testing.T, root string) []string {
	t.Helper()
	return strings.Fields(docker(t, "ps", "-aq", "--filter", "label=bunji.session",
		"--filter", "network="+pack.ProjectNameOf(root)+"_default"))
}

func removeSessions(t *testing.T, root string) {
	t.Helper()
	for _, id := range sessionsOf(t, root) {
		_ = exec.Command("docker", "rm", "-f", "-v", id).Run()
	}
}

// T-REP-02.1 for an application with the address of its database written in the code (HU-REP-02), with Docker, in
// Node with MySQL and in Python with PostgreSQL: each of two sessions reaches its own database, with the data of the
// template; what one writes the other never sees; and no session container mounts anything.
func TestREP02_1_HardcodedDatabaseAddressPerSession(t *testing.T) {
	buildReplica(t)
	for _, app := range hookApps {
		t.Run(app.name, func(t *testing.T) {
			d, root := deployHookApp(t, app.start(t, freePort(t)))
			a, b := newVisitor(t, d.Token), newVisitor(t, d.Token)
			logs := func() string {
				out, _ := exec.Command("docker", "logs", "--tail", "30",
					containerOf(t, root, pack.ReplicaService)).CombinedOutput()
				return string(out)
			}
			a.logs, b.logs = logs, logs
			t.Logf("preparation: %v and %v", a.ready(), b.ready())

			a.post("/", url.Values{"text": {"solo de A"}})
			b.post("/", url.Values{"text": {"solo de B"}})

			assertNotes(t, a, "solo de A", "solo de B")
			assertNotes(t, b, "solo de B", "solo de A")
			ids := sessionsOf(t, root)
			if len(ids) != 2 {
				t.Fatalf("session containers = %v", ids)
			}
			for _, id := range ids {
				if mounts := strings.TrimSpace(docker(t, "inspect", "-f", "{{len .Mounts}}", id)); mounts != "0" {
					t.Fatalf("the session container has %s mounts", mounts)
				}
			}
		})
	}
}

// assertNotes checks that the visitor sees the template and its own note, and not the one of the other.
func assertNotes(t *testing.T, v *visitor, own, other string) {
	t.Helper()
	page := v.get("/")
	if !strings.Contains(page, "de la plantilla") || !strings.Contains(page, own) || strings.Contains(page, other) {
		t.Fatalf("want the template and %q without %q, got:\n%.400s", own, other, page)
	}
}

// T-EMP-02.1 for the same applications without sessions (HU-EMP-02): the deployment mounts the hooks from the package,
// so the application reaches the database of the deployment.
func TestEMP02_1_HardcodedDatabaseAddressWithoutSessions(t *testing.T) {
	buildReplica(t)
	for _, app := range hookApps {
		t.Run(app.name, func(t *testing.T) {
			src := app.start(t, freePort(t))
			src.Sessions = nil
			d, _ := deployHookApp(t, src)
			// The application may still be starting when the replica answers.
			var page string
			for range 30 {
				if page = newVisitor(t, d.Token).get("/"); strings.Contains(page, "de la plantilla") {
					return
				}
				time.Sleep(time.Second)
			}
			t.Fatalf("the application does not show the data of its database:\n%.400s", page)
		})
	}
}
