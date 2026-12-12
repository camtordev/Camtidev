package dbclone_test

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	_ "modernc.org/sqlite"

	"github.com/camtordev/bunji/internal/dbclone"
)

// steppingClock advances 7 ms on every reading, so each clone has a known duration.
type steppingClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *steppingClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(7 * time.Millisecond)
	return c.t
}

type runner struct{ cmds []string }

func (r *runner) Run(_ context.Context, command ...string) (string, error) {
	r.cmds = append(r.cmds, strings.Join(command, " "))
	return "", nil
}

func newSQLite(t *testing.T, log io.Writer) (dbclone.Cloner, string) {
	t.Helper()
	dir := t.TempDir()
	src := filepath.Join(dir, "app.sqlite")
	db, err := sql.Open("sqlite", src)
	require.NoError(t, err)
	_, err = db.Exec(`CREATE TABLE users(id INTEGER PRIMARY KEY, name TEXT); INSERT INTO users(name) VALUES ('ana')`)
	require.NoError(t, err)
	require.NoError(t, db.Close())
	c, err := dbclone.New(dbclone.Config{Engine: dbclone.EngineSQLite, Database: src, Dir: filepath.Join(dir, "t"),
		Clock: &steppingClock{}, Clones: log})
	require.NoError(t, err)
	return c, dir
}

func count(t *testing.T, dsn string) int {
	t.Helper()
	db, err := sql.Open("sqlite", dsn)
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	var n int
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM users`).Scan(&n))
	return n
}

func TestDAT05_SQLiteTemplateIsReadOnlyAndClonesAreIndependent(t *testing.T) {
	c, dir := newSQLite(t, nil)
	ctx := context.Background()
	require.NoError(t, c.MakeTemplate(ctx))

	// T-DAT-05.1: the template is read only. The mode bits are always checked; the write attempt only where the
	// kernel enforces them (root ignores them).
	tplPath := filepath.Join(dir, "t", "template.sqlite")
	st, err := os.Stat(tplPath)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o444), st.Mode().Perm())
	if os.Geteuid() != 0 {
		tpl, err := sql.Open("sqlite", "file:"+tplPath)
		require.NoError(t, err)
		_, err = tpl.Exec(`INSERT INTO users(name) VALUES ('x')`)
		_ = tpl.Close()
		require.Error(t, err)
	}

	// T-DAT-05.2: two clones; a row in one is in neither the other nor the template.
	a, err := c.Clone(ctx, "s_a")
	require.NoError(t, err)
	b, err := c.Clone(ctx, "s_b")
	require.NoError(t, err)
	db, err := sql.Open("sqlite", a.DSN)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO users(name) VALUES ('only-in-a')`)
	require.NoError(t, err)
	require.NoError(t, db.Close())
	assert.Equal(t, 2, count(t, a.DSN))
	assert.Equal(t, 1, count(t, b.DSN))
	assert.Equal(t, 1, count(t, "file:"+filepath.Join(dir, "t", "template.sqlite?mode=ro")))

	require.NoError(t, c.Drop(ctx, "s_a"))
	require.NoError(t, c.Drop(ctx, "s_a"), "dropping twice is not an error")
}

func TestDAT05_3_4_MethodAndDurationOfEachCloneAreRecorded(t *testing.T) {
	var log bytes.Buffer
	c, _ := newSQLite(t, &log)
	require.NoError(t, c.MakeTemplate(context.Background()))
	for i := 0; i < 10; i++ {
		tg, err := c.Clone(context.Background(), "s_"+string(rune('a'+i)))
		require.NoError(t, err)
		assert.Equal(t, dbclone.MethodFileCopy, tg.Method)
		assert.Equal(t, 7*time.Millisecond, tg.Duration)
	}
	lines := strings.Split(strings.TrimSpace(log.String()), "\n")
	require.Len(t, lines, 10)
	var r struct {
		Method     string `json:"method"`
		DurationMS int64  `json:"duration_ms"`
	}
	require.NoError(t, json.Unmarshal([]byte(lines[0]), &r))
	assert.Equal(t, "file-copy", r.Method)
	assert.EqualValues(t, 7, r.DurationMS)
}

func TestPostgresUsesTemplateDatabase(t *testing.T) {
	r := &runner{}
	c, err := dbclone.New(dbclone.Config{Engine: dbclone.EnginePostgres, Runner: r, Clock: &steppingClock{},
		Database: "app", User: "sandbox", Password: "pw", Host: "db", Port: 5432})
	require.NoError(t, err)
	require.NoError(t, c.MakeTemplate(context.Background()))
	tg, err := c.Clone(context.Background(), "sess_1")
	require.NoError(t, err)
	require.NoError(t, c.Drop(context.Background(), "sess_1"))

	assert.Equal(t, dbclone.MethodTemplateDatabase, tg.Method)
	assert.Equal(t, "postgresql://sandbox:pw@db:5432/sess_1", tg.DSN)
	require.Len(t, r.cmds, 3)
	assert.Contains(t, r.cmds[0], `ALTER DATABASE "app" WITH IS_TEMPLATE true ALLOW_CONNECTIONS false`)
	assert.Contains(t, r.cmds[1], `CREATE DATABASE "sess_1" TEMPLATE "app"`)
	assert.Contains(t, r.cmds[2], `DROP DATABASE IF EXISTS "sess_1"`)
}

func TestMySQLDumpsOnceAndRestoresPerClone(t *testing.T) {
	r := &runner{}
	c, err := dbclone.New(dbclone.Config{Engine: dbclone.EngineMySQL, Runner: r, Clock: &steppingClock{},
		Database: "app", User: "sandbox", Password: "pw", Host: "db", Port: 3306, DumpCommand: "mariadb-dump"})
	require.NoError(t, err)
	require.NoError(t, c.MakeTemplate(context.Background()))
	tg, err := c.Clone(context.Background(), "sess_1")
	require.NoError(t, err)

	assert.Equal(t, dbclone.MethodDumpRestore, tg.Method)
	require.Len(t, r.cmds, 4)
	assert.Contains(t, r.cmds[0], "mariadb-dump --single-transaction --routines --triggers")
	assert.Contains(t, r.cmds[1], "REVOKE ALL PRIVILEGES ON `app`.* FROM 'sandbox'")
	assert.Contains(t, r.cmds[1], "GRANT SELECT ON `app`.*")
	assert.Contains(t, r.cmds[2], "CREATE DATABASE `sess_1`")
	assert.Contains(t, r.cmds[3], "< /tmp/bunji-template.sql")
}

func TestNamesAreCheckedAndConfigIsValidated(t *testing.T) {
	c, err := dbclone.New(dbclone.Config{Engine: dbclone.EnginePostgres, Runner: &runner{}, Clock: &steppingClock{}})
	require.NoError(t, err)
	for _, bad := range []string{"", "a-b", `x"; DROP DATABASE app; --`, "Upper", "1abc"} {
		_, err := c.Clone(context.Background(), bad)
		assert.ErrorIs(t, err, dbclone.ErrBadName, bad)
	}
	_, err = dbclone.New(dbclone.Config{Engine: "oracle", Clock: &steppingClock{}})
	assert.Error(t, err)
	_, err = dbclone.New(dbclone.Config{Engine: dbclone.EnginePostgres, Clock: &steppingClock{}})
	assert.Error(t, err)
	_, err = dbclone.New(dbclone.Config{Engine: dbclone.EngineSQLite, Clock: &steppingClock{}})
	assert.Error(t, err)
}
