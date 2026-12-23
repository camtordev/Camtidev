//go:build integration

package seed_test

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/seed"
)

// imgPython is a Python image without the sqlite3 shell, so the stage must open the file with python3.
const imgPython = "python:3.12-alpine@sha256:3ed2b2d6f92e4b4fce1ae0ea0e6759f05799626387ec288962e947565ab7d3dc"

// dockerApp is the web component of a Django or Flask application on SQLite: one container, no database service.
type dockerApp struct{ id string }

func (d dockerApp) WebComponent() string { return "app" }
func (d dockerApp) WebFramework() string { return "django" }

func (d dockerApp) Exec(ctx context.Context, _ string, env map[string]string, command ...string) (string, error) {
	args := []string{"exec"}
	cmd := exec.CommandContext(ctx, "docker")
	cmd.Env = os.Environ()
	for k, v := range env {
		args = append(args, "-e", k) // the value travels in the environment of the docker client
		cmd.Env = append(cmd.Env, k+"="+v)
	}
	cmd.Args = append(append(append(cmd.Args, args...), d.id), command...)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// boardsDjango is the schema django-beginners-guide leaves after migrate, with the history of the migrations.
const boardsDjango = `
CREATE TABLE "django_migrations" ("id" integer NOT NULL PRIMARY KEY AUTOINCREMENT, "app" varchar(255) NOT NULL,
  "name" varchar(255) NOT NULL, "applied" datetime NOT NULL);
INSERT INTO django_migrations (app, name, applied) VALUES ('boards', '0001_initial', '2025-01-01 00:00:00');
CREATE TABLE "auth_user" ("id" integer NOT NULL PRIMARY KEY AUTOINCREMENT, "password" varchar(128) NOT NULL,
  "is_superuser" bool NOT NULL, "username" varchar(150) NOT NULL UNIQUE, "email" varchar(254) NOT NULL);
CREATE TABLE "boards_board" ("id" integer NOT NULL PRIMARY KEY AUTOINCREMENT, "name" varchar(30) NOT NULL UNIQUE,
  "description" varchar(100) NOT NULL);
CREATE TABLE "boards_topic" ("id" integer NOT NULL PRIMARY KEY AUTOINCREMENT, "subject" varchar(255) NOT NULL,
  "views" integer unsigned NOT NULL CHECK ("views" >= 0),
  "board_id" integer NOT NULL REFERENCES "boards_board" ("id") DEFERRABLE INITIALLY DEFERRED,
  "starter_id" integer NOT NULL REFERENCES "auth_user" ("id") DEFERRABLE INITIALLY DEFERRED);
CREATE TABLE "boards_post" ("id" integer NOT NULL PRIMARY KEY AUTOINCREMENT, "message" text NOT NULL,
  "topic_id" integer NOT NULL REFERENCES "boards_topic" ("id") DEFERRABLE INITIALLY DEFERRED,
  "created_by_id" integer NOT NULL REFERENCES "auth_user" ("id") DEFERRABLE INITIALLY DEFERRED);`

// startApp starts the container with the schema in file and the variables env.
func startApp(t *testing.T, file string, env ...string) dockerApp {
	t.Helper()
	args := []string{"run", "-d", "--rm", "--label", "bunji.run=test-seed-sqlite", "-w", "/app"}
	for _, e := range env {
		args = append(args, "-e", e)
	}
	out, err := exec.Command("docker", append(args, imgPython, "sleep", "600")...).CombinedOutput()
	require.NoError(t, err, string(out))
	app := dockerApp{id: strings.TrimSpace(string(out))}
	t.Cleanup(func() { _ = exec.Command("docker", "rm", "-f", app.id).Run() })
	script := "import os, sqlite3; c = sqlite3.connect(os.environ['F']); c.executescript(os.environ['S']); c.close()"
	out2, err := app.Exec(ctx(t), "app", map[string]string{"F": file, "S": boardsDjango}, "python3", "-c", script)
	require.NoError(t, err, out2)
	return app
}

func sqliteValue(t *testing.T, app dockerApp, file, q string) string {
	t.Helper()
	script := "import os, sqlite3; c = sqlite3.connect(os.environ['F']); " +
		"print('\\n'.join('|'.join(map(str, r)) for r in c.execute(os.environ['Q'])))"
	out, err := app.Exec(ctx(t), "app", map[string]string{"F": file, "Q": q}, "python3", "-c", script)
	require.NoError(t, err, out)
	return strings.TrimSpace(out)
}

// T-DAT-03.1 and T-DAT-03.5 on a real SQLite file inside an application container: the file is found (by
// DATABASE_URL or by search), opened with python3, and every row respects the foreign keys and the unique columns.
func TestDAT03_RealSQLiteInTheAppContainerGetsValidRows(t *testing.T) {
	cases := []struct {
		name, file, why string
		env             []string
	}{
		{"database url", "/app/db.sqlite3", "DATABASE_URL", []string{"DATABASE_URL=sqlite:////app/db.sqlite3"}},
		{"search", "/app/data-dev.sqlite", "only SQLite file with tables under /app", nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			app := startApp(t, c.file, c.env...)
			rep, err := seed.New(seed.Deps{}).Prepare(ctx(t), seed.Input{System: app, SrcDir: t.TempDir(),
				Synthetic: &seed.Synthetic{Seed: 11, Lang: "en", Rows: 25}})

			require.NoError(t, err)
			assert.Equal(t, &seed.SQLiteFile{File: c.file, Client: "python3", Why: c.why}, rep.SQLite)
			for _, tb := range []string{"auth_user", "boards_board", "boards_topic", "boards_post"} {
				assert.Equal(t, "25", sqliteValue(t, app, c.file, "SELECT count(*) FROM "+tb), tb)
			}
			assert.Equal(t, "1", sqliteValue(t, app, c.file, "SELECT count(*) FROM django_migrations"))
			assert.Empty(t, sqliteValue(t, app, c.file, "PRAGMA foreign_key_check"), "no key points to a missing row")
			assert.Equal(t, "25|25", sqliteValue(t, app, c.file,
				"SELECT count(DISTINCT username), count(DISTINCT email || username) FROM auth_user"))
			assert.Equal(t, "25", sqliteValue(t, app, c.file, "SELECT count(DISTINCT name) FROM boards_board"))
			assert.Equal(t, "0", sqliteValue(t, app, c.file, "SELECT count(*) FROM boards_topic WHERE views < 0"))
		})
	}
}
