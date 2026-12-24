//go:build integration

package seed_test

import (
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
	"github.com/camtordev/bunji/internal/seed"
)

// client is a container with one of the ways to open a SQLite file, and how to run SQL in it.
type client struct {
	name, image string
	run         func(sql string) []string
}

var clients = []client{
	{"python", imgPython, func(sql string) []string {
		return []string{"python3", "-c", "import sqlite3,sys; c=sqlite3.connect('/app/a.sqlite'); " +
			"print('\\n'.join('|'.join(map(str,r)) for r in c.execute(sys.argv[1]))); c.commit()", sql}
	}},
	{"php", "php:8.4-apache", func(sql string) []string {
		return []string{"php", "-r", `$c=new SQLite3("/app/a.sqlite"); $r=$c->query($argv[1]);` +
			`while($r->numColumns()&&$x=$r->fetchArray(SQLITE3_NUM)) echo implode("|",$x),"\n";`, "--", sql}
	}},
	{"node", "node:22-slim", func(sql string) []string {
		return []string{"node", "--no-warnings", "-e",
			`const c=new (require("node:sqlite").DatabaseSync)("/app/a.sqlite");` +
				`const q=process.argv[1]; if(/^select/i.test(q)) for(const r of c.prepare(q).all()) ` +
				`console.log(Object.values(r).join("|")); else c.exec(q);`, sql}
	}},
}

func startContainer(t *testing.T, image string, command ...string) dockerApp {
	t.Helper()
	args := append([]string{"run", "-d", "--rm", "--label", "bunji.run=test-seed-snapshot"}, command...)
	i := len(args)
	for n, a := range args {
		if a == "IMAGE" {
			args[n], i = image, n
		}
	}
	require.Less(t, i, len(args))
	out, err := exec.Command("docker", args...).CombinedOutput()
	require.NoError(t, err, string(out))
	app := dockerApp{id: strings.TrimSpace(string(out)[strings.LastIndex(strings.TrimSpace(string(out)), "\n")+1:])}
	t.Cleanup(func() { _ = exec.Command("docker", "rm", "-f", "-v", app.id).Run() })
	return app
}

// CA-EXP-04.1 on a real SQLite file, with each client that a container may have: what comes after the snapshot goes
// away, new tables too, and the synthetic data also reach the file with that client.
func TestEXP04_1_SnapshotOfSQLite(t *testing.T) {
	for _, c := range clients {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			app := startContainer(t, c.image, "-w", "/app", "IMAGE", "sleep", "600")
			run := func(sql string) string {
				out, err := app.Exec(ctx(t), "app", nil, c.run(sql)...)
				require.NoError(t, err, out)
				return strings.TrimSpace(out)
			}
			run("CREATE TABLE notes (id integer PRIMARY KEY, text varchar(40) NOT NULL)")
			rep, err := seed.New(seed.Deps{}).Prepare(ctx(t), seed.Input{System: app, SrcDir: t.TempDir(),
				Synthetic: &seed.Synthetic{Seed: 11, Lang: "es", Rows: 5}})
			require.NoError(t, err)
			require.NotNil(t, rep.SQLite, "%+v", rep)
			before := run("SELECT * FROM notes ORDER BY id")
			require.Len(t, strings.Split(before, "\n"), 5, "%+v", rep)
			snap, err := seed.SnapshotterOf(ctx(t), app, recipe.Recipe{})
			require.NoError(t, err)
			require.NoError(t, snap.Snapshot(ctx(t)))

			run("DELETE FROM notes WHERE id < 3")
			run("INSERT INTO notes (text) VALUES ('Valor de prueba')")
			run("CREATE TABLE junk (id integer)")
			require.NoError(t, snap.Restore(ctx(t)))

			assert.Equal(t, before, run("SELECT * FROM notes ORDER BY id"))
			assert.Equal(t, "0", run("SELECT count(*) FROM sqlite_master WHERE name = 'junk'"))
		})
	}
}

// CA-EXP-04.1 on a real MongoDB: the databases of the application come back as they were, with their indexes.
func TestEXP04_1_SnapshotOfMongoDB(t *testing.T) {
	t.Parallel()
	service := sandbox.MongoService("db")
	app := startContainer(t, service.Image, "IMAGE")
	run := func(js string) string {
		out, err := app.Exec(ctx(t), "db", nil, "mongosh", "--quiet", "shop", "--eval", js)
		require.NoError(t, err, out)
		return strings.TrimSpace(out)
	}
	require.Eventually(t, func() bool {
		_, err := app.Exec(ctx(t), "db", nil, "mongosh", "--quiet", "--eval", "db.adminCommand('ping')")
		return err == nil
	}, time.Minute, time.Second)
	run(`db.books.createIndex({name: 1}, {unique: true}); db.books.insertMany([{name: "a"}, {name: "b"}])`)
	const state = `JSON.stringify([db.books.distinct("name"), db.books.getIndexes().length, db.getCollectionNames()])`
	before := run(state)
	snap, err := seed.SnapshotterOf(ctx(t), app, recipe.Recipe{Services: []recipe.Service{service}})
	require.NoError(t, err)
	require.NoError(t, snap.Snapshot(ctx(t)))

	run(`db.books.deleteOne({name: "a"}); db.books.insertOne({name: "Valor de prueba"}); db.junk.insertOne({x: 1})`)
	run(`db.getSiblingDB("other").junk.insertOne({x: 1})`)
	require.NoError(t, snap.Restore(ctx(t)))

	assert.Equal(t, before, run(state))
	assert.NotContains(t, run(`JSON.stringify(db.adminCommand({listDatabases: 1}).databases)`), "other")
}
