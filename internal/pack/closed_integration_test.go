//go:build integration

package pack_test

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
	"github.com/camtordev/bunji/internal/model"
	"github.com/camtordev/bunji/internal/model/modeltest"
	"github.com/camtordev/bunji/internal/pack"
	"github.com/camtordev/bunji/internal/pipeline"
	"github.com/camtordev/bunji/internal/simulators"
)

const itSimulators = "bunji-sim:itest"

var closedApp = hookApp{name: "closed", language: "python", file: "closed.py", base: hookApps[1].base,
	install: "true", command: `["python", "closed.py"]`, port: 5000}

// buildSimulators builds the bunji-sim image from the current code.
func buildSimulators(t *testing.T) {
	t.Helper()
	_, file, _, _ := runtime.Caller(0)
	bin := filepath.Join(t.TempDir(), "bunji-sim")
	build := exec.Command("go", "build", "-o", bin, "./cmd/bunji-sim")
	build.Dir = filepath.Join(filepath.Dir(file), "..", "..")
	build.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build bunji-sim: %v\n%s", err, out)
	}
	_ = exec.Command("docker", "rmi", "-f", itSimulators).Run()
	must(t, sandbox.EnsureSimulatorsImage(context.Background(), sandbox.ExecCommander{}, itSimulators,
		func() (string, error) { return bin, nil }))
	t.Cleanup(func() { _ = exec.Command("docker", "rmi", "-f", itSimulators).Run() })
}

// startClosedRun runs closedApp as bunji generate does by default: in a closed network, behind the gateway and with
// the simulators; then its seeder writes a note in the SQLite file of the container.
func startClosedRun(t *testing.T, port int) pack.Source {
	t.Helper()
	dir := t.TempDir()
	stage := simulators.NewStage(nil)
	sims := filepath.Join(dir, simulators.StageName)
	must(t, os.MkdirAll(sims, 0o755))
	must(t, stage.Run(context.Background(), pipeline.StageEnv{Dir: sims}))
	rc := sandbox.WithEntryGateway(recipe.Recipe{Method: recipe.MethodRailpack, Components: []recipe.Component{
		{Name: "app", Language: closedApp.language, Image: closedApp.build(t), Port: closedApp.port}}})
	iso := &sandbox.Isolation{TrustDir: filepath.Join(sims, simulators.TrustDirName),
		Simulators: &sandbox.SimulatorsService{Image: itSimulators, Volumes: []string{sims + ":/sim"},
			Env: map[string]string{"BUNJI_SIM_DIR": "/sim"}}}
	project := fmt.Sprintf("bunji-closed-it-%d", time.Now().UnixNano())
	compose, err := sandbox.RenderIsolated(project, project, rc, map[string]map[string]string{"app": {}}, iso)
	must(t, err)
	file := filepath.Join(dir, "compose.yml")
	must(t, os.WriteFile(file, compose, 0o600))
	must(t, os.WriteFile(filepath.Join(dir, "recipe.yml"), []byte("version: 1\nmethod: railpack\n"), 0o600))
	must(t, os.WriteFile(filepath.Join(dir, "Caddyfile"), []byte(":80 {\n\treverse_proxy app:5000\n}\n"), 0o644))
	t.Cleanup(func() { _ = exec.Command("docker", "compose", "-p", project, "-f", file, "down", "-v").Run() })
	docker(t, "compose", "-p", project, "-f", file, "up", "-d", "--wait")
	docker(t, "compose", "-p", project, "-f", file, "exec", "-T", "app", "python", "-c",
		"import sqlite3; db = sqlite3.connect('/app/notes.sqlite3'); "+
			"db.execute('CREATE TABLE IF NOT EXISTS notes (id integer PRIMARY KEY, text text)'); "+
			"db.execute(\"INSERT INTO notes (text) VALUES ('de la plantilla')\"); db.commit()")
	published := filepath.Join(dir, "published")
	store, err := model.NewStore()
	must(t, err)
	must(t, store.Save(context.Background(), published, modeltest.FLAR(t)))
	return pack.Source{ProjectSHA: strings.Repeat("e", 40), ToolVersion: "it", ComposeProject: project,
		ComposeFile: file, ProjectDir: dir, PublishedDir: published, RecipeFile: filepath.Join(dir, "recipe.yml"),
		ReplicaImage: itReplica, Components: []string{"app"},
		Deploy: []byte(fmt.Sprintf("version: 1\nport: %d\npublic_url: http://localhost:%d\nidle_timeout: 10m\n",
			port, port)),
		Sessions: &pack.Sessions{SocketProxyImage: pack.SocketProxyImage, Web: "app", WebPort: closedApp.port}}
}

// T-EMP-01.1 and T-EMP-02.1 for a run as bunji generate leaves it by default, closed and with simulators, which could
// not be packaged: the deployment starts while the run is still up, has the data that the application wrote in its
// own files and reaches the simulated services over HTTPS, with and without a session per link.
func TestEMP01_1_ClosedRunWithDocker(t *testing.T) {
	buildReplica(t)
	buildSimulators(t)
	for _, sessions := range []bool{true, false} {
		t.Run(fmt.Sprintf("sessions=%v", sessions), func(t *testing.T) {
			src := startClosedRun(t, freePort(t))
			if !sessions {
				src.Sessions = nil
			}
			d, root := deployHookApp(t, src)
			t.Cleanup(func() { removeClosedSessions(t, root) })
			v := closedVisitor(t, d, root, sessions)

			v.post("/", url.Values{"text": {"mia"}})

			assertPage(t, v, "/", "de la plantilla", "mia")
			assertPage(t, v, "/pay", "paid ")
			if sessions {
				other := closedVisitor(t, d, root, sessions)
				assertPage(t, other, "/", "de la plantilla")
				if strings.Contains(other.get("/"), "mia") {
					t.Error("a session sees the note of another one")
				}
			}
		})
	}
}

func assertPage(t *testing.T, v *visitor, path string, want ...string) {
	t.Helper()
	page := v.get(path)
	for _, text := range want {
		if !strings.Contains(page, text) {
			t.Errorf("%s without %q: %.300s", path, text, page)
		}
	}
}

// closedVisitor opens the replica and waits for the application to answer.
func closedVisitor(t *testing.T, d pack.Deployment, root string, sessions bool) *visitor {
	t.Helper()
	v := newVisitor(t, d.Token)
	v.logs = func() string {
		out, _ := exec.Command("docker", "logs", "--tail", "30",
			containerOf(t, root, pack.ReplicaService)).CombinedOutput()
		return string(out)
	}
	if sessions {
		v.ready()
		return v
	}
	// Without sessions, the application may still be starting when the replica answers.
	for i := 0; i < 30 && !strings.Contains(v.get("/"), "de la plantilla"); i++ {
		time.Sleep(time.Second)
	}
	return v
}

// removeClosedSessions removes the session containers of a closed deployment, which are on its internal network.
func removeClosedSessions(t *testing.T, root string) {
	t.Helper()
	for _, id := range strings.Fields(docker(t, "ps", "-aq", "--filter", "label=bunji.session",
		"--filter", "network="+pack.ProjectNameOf(root)+"_"+sandbox.NetworkSandbox)) {
		_ = exec.Command("docker", "rm", "-f", "-v", id).Run()
	}
}
