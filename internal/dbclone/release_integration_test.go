//go:build integration

package dbclone_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/dbclone"
)

// restoreHeld takes a snapshot, leaves a connection of the application in the middle of a transaction that read the
// table, and restores: it must not wait for a connection that never ends (cbt-flask).
func restoreHeld(t *testing.T, r dockerRunner, cfg dbclone.Config, sql func(string) (string, error), hold ...string) {
	t.Helper()
	ctx := context.Background()
	_, err := sql("CREATE TABLE t(id int); INSERT INTO t VALUES (1);")
	require.NoError(t, err)
	cfg.Runner, cfg.Database = r, "app"
	s, err := dbclone.NewSnapshotter(cfg)
	require.NoError(t, err)
	require.NoError(t, s.Snapshot(ctx))
	go func() { _, _ = r.Run(ctx, hold...) }()
	time.Sleep(3 * time.Second) // the other connection reads the table

	limited, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	require.NoError(t, s.Restore(limited))

	out, err := sql("SELECT COUNT(*) FROM t;")
	require.NoError(t, err)
	assert.Contains(t, out, "1")
}

// CA-EXP-04.1 on MySQL.
func TestEXP04_1_MySQLRestoreWithAnOpenTransaction(t *testing.T) {
	r := startDB(t, imgMySQL, "MYSQL_DATABASE=app", "MYSQL_ROOT_PASSWORD=sandbox")
	sql := func(q string) (string, error) {
		return r.Run(context.Background(), "mysql", "-h127.0.0.1", "-uroot", "-psandbox", "app", "-e", q)
	}
	waitFor(t, r, "mysql", "-h127.0.0.1", "-uroot", "-psandbox", "app", "-e", "SELECT 1")
	restoreHeld(t, r, dbclone.Config{Engine: dbclone.EngineMySQL, Password: "sandbox"}, sql, "sh", "-c",
		`(echo "START TRANSACTION; SELECT * FROM t;"; sleep 100) | mysql -uroot -psandbox app`)
}

// CA-EXP-04.1 on PostgreSQL.
func TestEXP04_1_PostgresRestoreWithAnOpenTransaction(t *testing.T) {
	r := startDB(t, imgPostgres, "POSTGRES_DB=app", "POSTGRES_USER=sandbox", "POSTGRES_PASSWORD=sandbox")
	sql := func(q string) (string, error) {
		return r.Run(context.Background(), "psql", "-h127.0.0.1", "-U", "sandbox", "-d", "app", "-c", q)
	}
	waitFor(t, r, "psql", "-h127.0.0.1", "-U", "sandbox", "-d", "app", "-c", "SELECT 1")
	restoreHeld(t, r, dbclone.Config{Engine: dbclone.EnginePostgres, User: "sandbox"}, sql, "sh", "-c",
		`(echo "BEGIN; SELECT * FROM t;"; sleep 100) | psql -U sandbox -d app`)
}
