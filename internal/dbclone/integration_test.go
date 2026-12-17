//go:build integration

package dbclone_test

import (
	"context"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/dbclone"
)

// Official images pinned by digest, the same as the sandbox uses.
const (
	imgPostgres = "postgres:17-alpine@sha256:266d3c257594e195b309ae9d1805e54c788f1d7b375f56bf6c367aac6c917e7b"
	imgMySQL    = "mysql:8.4@sha256:a0225d1ea6631c8bc2385dc4c2faba17bbf1834ecf369e1659a9a382bd8d5dd7"
)

type dockerRunner struct{ id string }

func (d dockerRunner) Run(ctx context.Context, command ...string) (string, error) {
	out, err := exec.CommandContext(ctx, "docker", append([]string{"exec", d.id}, command...)...).CombinedOutput()
	return string(out), err
}

func startDB(t *testing.T, image string, env ...string) dockerRunner {
	t.Helper()
	args := []string{"run", "-d", "--rm", "--label", "bunji.run=test-dbclone"}
	for _, e := range env {
		args = append(args, "-e", e)
	}
	out, err := exec.Command("docker", append(args, image)...).CombinedOutput()
	require.NoError(t, err, string(out))
	id := strings.TrimSpace(string(out))
	t.Cleanup(func() { _ = exec.Command("docker", "rm", "-f", id).Run() })
	return dockerRunner{id: id}
}

func waitFor(t *testing.T, r dockerRunner, command ...string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Minute)
	for time.Now().Before(deadline) {
		if _, err := r.Run(context.Background(), command...); err == nil {
			return
		}
		time.Sleep(time.Second)
	}
	t.Fatal("database did not start")
}

type realClock struct{}

func (realClock) Now() time.Time { return time.Now() }

// T-DAT-05.1 and T-DAT-05.2 on PostgreSQL: the template rejects connections, and a row inserted in one clone is in
// neither the other clone nor the template.
func TestDAT05_PostgresTemplateAndClones(t *testing.T) {
	r := startDB(t, imgPostgres, "POSTGRES_DB=app", "POSTGRES_USER=sandbox", "POSTGRES_PASSWORD=sandbox")
	waitFor(t, r, "pg_isready", "-U", "sandbox", "-d", "app")
	ctx := context.Background()
	psql := func(db, sql string) (string, error) {
		return r.Run(ctx, "psql", "-U", "sandbox", "-d", db, "-At", "-c", sql)
	}
	_, err := psql("app", "CREATE TABLE t(id int); INSERT INTO t VALUES (1)")
	require.NoError(t, err)
	c, err := dbclone.New(dbclone.Config{Engine: dbclone.EnginePostgres, Runner: r, Clock: realClock{},
		Database: "app", User: "sandbox", Password: "sandbox", Host: "db", Port: 5432})
	require.NoError(t, err)
	require.NoError(t, c.MakeTemplate(ctx))

	_, err = psql("app", "SELECT 1")
	assert.Error(t, err, "the template does not accept connections")
	_, err = c.Clone(ctx, "s_a")
	require.NoError(t, err)
	_, err = c.Clone(ctx, "s_b")
	require.NoError(t, err)
	_, err = psql("s_a", "INSERT INTO t VALUES (2)")
	require.NoError(t, err)
	a, _ := psql("s_a", "SELECT count(*) FROM t")
	b, _ := psql("s_b", "SELECT count(*) FROM t")
	assert.Equal(t, "2", strings.TrimSpace(a))
	assert.Equal(t, "1", strings.TrimSpace(b))
	require.NoError(t, c.Drop(ctx, "s_a"))
}

// T-DAT-05.1 and T-DAT-05.2 on MySQL: dump once, restore per clone, template read only for the application user.
func TestDAT05_MySQLDumpAndRestore(t *testing.T) {
	r := startDB(t, imgMySQL, "MYSQL_DATABASE=app", "MYSQL_USER=sandbox", "MYSQL_PASSWORD=sandbox",
		"MYSQL_ROOT_PASSWORD=sandbox")
	waitFor(t, r, "mysqladmin", "ping", "-h", "127.0.0.1", "-usandbox", "-psandbox")
	ctx := context.Background()
	my := func(user, db, sql string) (string, error) {
		// MYSQL_PWD keeps the client's "password on the command line" warning out of the output.
		return r.Run(ctx, "env", "MYSQL_PWD=sandbox", "mysql", "-N", "-u"+user, db, "-e", sql)
	}
	_, err := my("root", "app", "CREATE TABLE t(id int); INSERT INTO t VALUES (1)")
	require.NoError(t, err)
	c, err := dbclone.New(dbclone.Config{Engine: dbclone.EngineMySQL, Runner: r, Clock: realClock{}, Dir: "/tmp",
		Database: "app", User: "sandbox", Password: "sandbox", Host: "db", Port: 3306})
	require.NoError(t, err)
	require.NoError(t, c.MakeTemplate(ctx))

	_, err = my("sandbox", "app", "INSERT INTO t VALUES (9)")
	assert.Error(t, err, "the template rejects writes from the application user")
	_, err = c.Clone(ctx, "s_a")
	require.NoError(t, err)
	_, err = c.Clone(ctx, "s_b")
	require.NoError(t, err)
	_, err = my("sandbox", "s_a", "INSERT INTO t VALUES (2)")
	require.NoError(t, err)
	a, _ := my("sandbox", "s_a", "SELECT count(*) FROM t")
	b, _ := my("sandbox", "s_b", "SELECT count(*) FROM t")
	assert.Equal(t, "2", strings.TrimSpace(a))
	assert.Equal(t, "1", strings.TrimSpace(b))
	require.NoError(t, c.Drop(ctx, "s_a"))
}

// HU-EXP-04 on PostgreSQL: a row deleted after the snapshot comes back with Restore, and the sequence too.
func TestEXP04_PostgresSnapshotRestore(t *testing.T) {
	r := startDB(t, imgPostgres, "POSTGRES_DB=app", "POSTGRES_USER=sandbox", "POSTGRES_PASSWORD=sandbox")
	waitFor(t, r, "pg_isready", "-U", "sandbox", "-d", "app")
	ctx := context.Background()
	psql := func(sql string) string {
		out, err := r.Run(ctx, "psql", "-U", "sandbox", "-d", "app", "-At", "-c", sql)
		require.NoError(t, err, out)
		return strings.TrimSpace(out)
	}
	psql("CREATE TABLE c(id serial PRIMARY KEY, name text); INSERT INTO c(name) VALUES ('ana'), ('luis')")
	s, err := dbclone.NewSnapshotter(dbclone.Config{Engine: dbclone.EnginePostgres, Runner: r, Database: "app",
		User: "sandbox"})
	require.NoError(t, err)
	require.NoError(t, s.Snapshot(ctx))
	psql("DELETE FROM c WHERE name = 'ana'; INSERT INTO c(name) VALUES ('eva')")
	require.NoError(t, s.Restore(ctx))
	assert.Equal(t, "ana|luis", strings.ReplaceAll(psql("SELECT name FROM c ORDER BY id"), "\n", "|"))
	assert.Equal(t, "3", psql("SELECT nextval('c_id_seq')"))
}

// HU-EXP-04 on MySQL: a row deleted after the snapshot comes back with Restore.
func TestEXP04_MySQLSnapshotRestore(t *testing.T) {
	r := startDB(t, imgMySQL, "MYSQL_DATABASE=app", "MYSQL_USER=sandbox", "MYSQL_PASSWORD=sandbox",
		"MYSQL_ROOT_PASSWORD=sandbox")
	waitFor(t, r, "mysqladmin", "ping", "-h", "127.0.0.1", "-usandbox", "-psandbox")
	ctx := context.Background()
	my := func(sql string) string {
		out, err := r.Run(ctx, "mysql", "-N", "-uroot", "-psandbox", "app", "-e", sql)
		require.NoError(t, err, out)
		lines := strings.Split(strings.TrimSpace(out), "\n")
		return lines[len(lines)-1]
	}
	my("CREATE TABLE c(id int PRIMARY KEY, name text); INSERT INTO c VALUES (1, 'ana'), (2, 'luis')")
	s, err := dbclone.NewSnapshotter(dbclone.Config{Engine: dbclone.EngineMySQL, Runner: r, Database: "app",
		Password: "sandbox"})
	require.NoError(t, err)
	require.NoError(t, s.Snapshot(ctx))
	my("DELETE FROM c WHERE id = 1")
	require.NoError(t, s.Restore(ctx))
	assert.Equal(t, "2", my("SELECT count(*) FROM c"))
}
