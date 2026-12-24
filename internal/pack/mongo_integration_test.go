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

	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
	"github.com/camtordev/bunji/internal/model"
	"github.com/camtordev/bunji/internal/model/modeltest"
	"github.com/camtordev/bunji/internal/pack"
	"github.com/camtordev/bunji/internal/replica"
)

// mongoHookFile is the hook of the sandbox for the addresses of MongoDB in the code.
const mongoHookFile = "mongo-redirect.cjs"

// mongoApps are the same application with the address of its MongoDB in a variable and written in its code, where only
// the hook of the sandbox reaches it.
var mongoApps = []hookApp{
	mongoApp("mongo-variable", map[string]string{"MONGO_URI": sandbox.MongoURI("db")}),
	mongoApp("mongo-code", map[string]string{"BUNJI_MONGO_URI": sandbox.MongoURI("db"),
		"NODE_OPTIONS": "--require /etc/bunji/" + mongoHookFile}),
}

func mongoApp(name string, env map[string]string) hookApp {
	return hookApp{name: name, language: "javascript", file: "mongo.js", base: hookApps[0].base,
		install: "npm install --no-audit --no-fund mongodb@6.12.0", command: `["node", "mongo.js"]`, port: 3000,
		env: env}
}

// startMongoRun runs the application with the compose file of the sandbox and its MongoDB, writes a note and a post in
// two databases, and returns the source of its package.
func startMongoRun(t *testing.T, a hookApp, port int) pack.Source {
	t.Helper()
	dir := t.TempDir()
	rc := recipe.Recipe{Services: []recipe.Service{sandbox.MongoService("db")},
		Components: []recipe.Component{{Name: "app", Language: a.language, Image: a.build(t), Port: a.port}}}
	project := fmt.Sprintf("bunji-mongo-it-%d", time.Now().UnixNano())
	compose, err := sandbox.RenderRecipe(project, project, rc, map[string]map[string]string{"app": a.env})
	must(t, err)
	hook, err := os.ReadFile(filepath.Join("..", "execution", "sandbox", mongoHookFile))
	must(t, err)
	must(t, os.WriteFile(filepath.Join(dir, mongoHookFile), hook, 0o600))
	must(t, os.Chmod(filepath.Join(dir, mongoHookFile), 0o644))
	file := filepath.Join(dir, "compose.yml")
	must(t, os.WriteFile(file, compose, 0o600))
	must(t, os.WriteFile(filepath.Join(dir, "recipe.yml"), []byte("version: 1\nmethod: railpack\n"), 0o600))
	t.Cleanup(func() { _ = exec.Command("docker", "compose", "-p", project, "-f", file, "down", "-v").Run() })
	docker(t, "compose", "-p", project, "-f", file, "up", "-d", "--wait")
	docker(t, "compose", "-p", project, "-f", file, "exec", "-T", "db", "mongosh", "--quiet", "--eval",
		`db.getSiblingDB("app").notes.insertOne({text: "de la plantilla"});
		db.getSiblingDB("counters").visits.insertOne({at: "seed"})`)
	published := filepath.Join(dir, "published")
	store, err := model.NewStore()
	must(t, err)
	must(t, store.Save(context.Background(), published, modeltest.FLAR(t)))
	return pack.Source{ProjectSHA: strings.Repeat("d", 40), ToolVersion: "it", ComposeProject: project,
		ComposeFile: file, ProjectDir: dir, Mongo: "db", PublishedDir: published,
		RecipeFile: filepath.Join(dir, "recipe.yml"), ReplicaImage: itReplica,
		Deploy: []byte(fmt.Sprintf("version: 1\nport: %d\npublic_url: http://localhost:%d\nidle_timeout: 10m\n",
			port, port)),
		Sessions: &pack.Sessions{SocketProxyImage: pack.SocketProxyImage}}
}

// T-REP-02.1, T-REP-03.1, T-REP-06.3 and T-REP-11.1 for an application with MongoDB, with Docker, with its address in a
// variable and in its code: each of two sessions sees the data of the run and only its own writes, in the database of
// the address and in one that the code names; a reset gives the template back and leaves nothing of the closed session;
// and the replica can run commands in no other container of the deployment.
func TestREP02_1_MongoDBPerSession(t *testing.T) {
	buildReplica(t)
	for _, app := range mongoApps {
		t.Run(app.name, func(t *testing.T) {
			d, root := deployHookApp(t, startMongoRun(t, app, freePort(t)))
			a, b := closedVisitor(t, d, root, true), closedVisitor(t, d, root, true)
			assertPage(t, a, "/", "de la plantilla", "posts: 1")

			a.post("/", url.Values{"text": {"solo de A"}})
			b.post("/", url.Values{"text": {"solo de B"}})
			b.post("/", url.Values{"text": {"otra de B"}})

			assertNotes(t, a, "solo de A", "solo de B")
			assertNotes(t, b, "solo de B", "solo de A")
			assertPage(t, a, "/", "posts: 2")
			assertPage(t, b, "/", "posts: 3")
			assertExecOnlyInMongo(t, root)

			before := mongoClones(t, root)
			a.post(replica.SessionResetPath, nil)
			t.Logf("preparation after a reset: %v", a.ready())
			assertPage(t, a, "/", "de la plantilla", "posts: 1")
			if strings.Contains(a.get("/"), "solo de A") {
				t.Error("after the reset A still sees its note")
			}
			assertNotes(t, b, "solo de B", "solo de A")
			after := mongoClones(t, root)
			if len(before) != 4 || len(after) != 4 || strings.Join(before, " ") == strings.Join(after, " ") {
				t.Errorf("the MongoDB of the closed session is still there: before %v, after %v", before, after)
			}
		})
	}
}

// mongoClones lists the folders of the sessions in the MongoDB container: one per session and one per port.
func mongoClones(t *testing.T, root string) []string {
	t.Helper()
	return strings.Fields(docker(t, "exec", containerOf(t, root, "db"), "ls", "/data/bunji-sessions"))
}

// assertExecOnlyInMongo asks the guard, from the replica, for a command in its own container and in the one of MongoDB.
func assertExecOnlyInMongo(t *testing.T, root string) {
	t.Helper()
	project := pack.ProjectNameOf(root)
	for service, allowed := range map[string]bool{"db": true, pack.ReplicaService: false, pack.GuardService: false} {
		out, _ := exec.Command("docker", "exec", containerOf(t, root, pack.ReplicaService), "wget", "-q", "-O-",
			"--header=Content-Type:application/json", `--post-data={"Cmd":["true"]}`,
			fmt.Sprintf("http://%s:%s/v1.44/containers/%s-%s-1/exec", pack.GuardService, pack.GuardPort, project,
				service)).CombinedOutput()
		if strings.Contains(string(out), `"Id"`) != allowed || strings.Contains(string(out), "403") == allowed {
			t.Errorf("command in %s allowed = %v, want %v: %s", service, !allowed, allowed, out)
		}
	}
}

// T-EMP-01.1 and T-EMP-02.1 for the same applications without sessions: the deployment has the data of the run in every
// database, and the application, which stops when it cannot connect, starts after MongoDB loaded them.
func TestEMP02_1_MongoDBWithoutSessions(t *testing.T) {
	buildReplica(t)
	for _, app := range mongoApps {
		t.Run(app.name, func(t *testing.T) {
			src := startMongoRun(t, app, freePort(t))
			src.Sessions = nil
			d, root := deployHookApp(t, src)
			assertPage(t, closedVisitor(t, d, root, false), "/", "de la plantilla", "posts: 1")
		})
	}
}
