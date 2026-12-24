package seed_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	_ "modernc.org/sqlite" // The files of the fake container are real SQLite databases.

	"github.com/camtordev/bunji/internal/seed"
)

// liteSystem is a web component without a database service: its SQLite files are real databases on the host, and
// the sqlite3 or python3 client of the seed stage runs the statement it receives in BUNJI_SQL on BUNJI_SQLITE_FILE.
type liteSystem struct {
	probe  string
	files  map[string]*sql.DB // path in the container -> database
	plain  map[string]bool    // files in the container that are not databases
	search []string
	calls  []call
}

func (l *liteSystem) WebComponent() string { return "app" }
func (l *liteSystem) WebFramework() string { return "django" }

func (l *liteSystem) Exec(ctx context.Context, comp string, env map[string]string, cmd ...string) (string, error) {
	l.calls = append(l.calls, call{comp, env, cmd})
	script := strings.Join(cmd, " ")
	switch {
	case strings.Contains(script, "printenv"):
		return l.probe, nil
	case strings.Contains(script, `[ -f "$f" ]`):
		var out []string
		for _, p := range cmd[4:] {
			if _, ok := l.files[p]; ok || l.plain[p] {
				out = append(out, p)
			}
		}
		return strings.Join(out, "\n"), nil
	case strings.Contains(script, "find "):
		return strings.Join(l.search, "\n"), nil
	case cmd[0] == "python3" || strings.Contains(script, "sqlite3 -batch"):
		db, ok := l.files[env["BUNJI_SQLITE_FILE"]]
		if !ok {
			return "sqlite3.DatabaseError: file is not a database", errors.New("exit status 1")
		}
		return query(ctx, db, env["BUNJI_SQL"])
	}
	return "", fmt.Errorf("unexpected command %q", script)
}

func query(ctx context.Context, db *sql.DB, q string) (string, error) {
	rs, err := db.QueryContext(ctx, q)
	if err != nil {
		return err.Error(), errors.New("exit status 1")
	}
	defer func() { _ = rs.Close() }()
	cols, _ := rs.Columns()
	var sb strings.Builder
	for rs.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rs.Scan(ptrs...); err != nil {
			return "", err
		}
		fields := make([]string, len(vals))
		for i, v := range vals {
			switch x := v.(type) {
			case nil:
			case []byte:
				fields[i] = string(x)
			default:
				fields[i] = fmt.Sprint(x)
			}
		}
		sb.WriteString(strings.Join(fields, "\t") + "\n")
	}
	return sb.String(), rs.Err()
}

const boardsSchema = `CREATE TABLE django_migrations (id integer PRIMARY KEY AUTOINCREMENT, app varchar(255) NOT NULL);
INSERT INTO django_migrations (app) VALUES ('boards');
CREATE TABLE boards_board (id integer PRIMARY KEY AUTOINCREMENT, name varchar(30) NOT NULL UNIQUE);
CREATE TABLE boards_topic (id integer PRIMARY KEY AUTOINCREMENT, subject varchar(255) NOT NULL,
  board_id integer NOT NULL REFERENCES boards_board (id));`

func liteFile(t *testing.T, schema string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "f.sqlite3")+"?_pragma=foreign_keys(1)")
	require.NoError(t, err)
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	if schema != "" {
		_, err = db.Exec(schema)
		require.NoError(t, err)
	}
	return db
}

func count(t *testing.T, db *sql.DB, table string) int {
	t.Helper()
	var n int
	require.NoError(t, db.QueryRow("SELECT count(*) FROM "+table).Scan(&n))
	return n
}

func prepareLite(t *testing.T, sys *liteSystem) *seed.Report {
	t.Helper()
	rep, err := seed.New(seed.Deps{}).Prepare(context.Background(), seed.Input{System: sys, SrcDir: t.TempDir(),
		Synthetic: &seed.Synthetic{Seed: 5, Lang: "en", Rows: 6}})
	require.NoError(t, err, "a missing SQLite file is a warning, never an error")
	return rep
}

// T-DAT-03.1 without a database service: the SQLite file that DATABASE_URL names gets the rows, through the python3
// client of the component; the statements travel in variables, never in the command line.
func TestDAT03_1_SQLiteFileOfTheConfigurationGetsTheRows(t *testing.T) {
	db := liteFile(t, boardsSchema)
	sys := &liteSystem{probe: "DATABASE_URL=sqlite:////app/db.sqlite3\nPWD=/app\nTOOL=python3\n",
		files: map[string]*sql.DB{"/app/db.sqlite3": db}}

	rep := prepareLite(t, sys)

	assert.Equal(t, &seed.SQLiteFile{File: "/app/db.sqlite3", Client: "python3", Why: "DATABASE_URL"}, rep.SQLite)
	require.NotNil(t, rep.Synthetic)
	assert.Equal(t, 6, count(t, db, "boards_board"))
	assert.Equal(t, 6, count(t, db, "boards_topic"))
	assert.Equal(t, 1, count(t, db, "django_migrations"), "framework tables are not touched")
	for _, c := range sys.calls {
		if c.command[0] == "python3" {
			assert.NotContains(t, strings.Join(c.command, " "), "INSERT")
			assert.Equal(t, "/app/db.sqlite3", c.env["BUNJI_SQLITE_FILE"])
		}
	}
}

// A relative SQLAlchemy URL is found in the instance folder of Flask-SQLAlchemy 3, with the sqlite3 shell.
func TestSQLiteRelativeURLIsFoundInTheInstanceFolder(t *testing.T) {
	db := liteFile(t, boardsSchema)
	sys := &liteSystem{probe: "SQLALCHEMY_DATABASE_URI=sqlite:///data.db\nPWD=/srv/app\nTOOL=sqlite3\n",
		files: map[string]*sql.DB{"/srv/app/instance/data.db": db}}

	rep := prepareLite(t, sys)

	assert.Equal(t, &seed.SQLiteFile{File: "/srv/app/instance/data.db", Client: "sqlite3",
		Why: "SQLALCHEMY_DATABASE_URI"}, rep.SQLite)
	assert.Equal(t, 6, count(t, db, "boards_topic"))
}

// Without configuration, the only file with tables under the working directory is used; files that are not SQLite
// and SQLite files without tables do not count.
func TestSQLiteSearchTakesTheOnlyFileWithTables(t *testing.T) {
	db := liteFile(t, boardsSchema)
	sys := &liteSystem{probe: "PWD=/app\nTOOL=python3\n", search: []string{"/app/cache.db", "/app/data-dev.sqlite",
		"/app/empty.sqlite3"}, plain: map[string]bool{"/app/cache.db": true},
		files: map[string]*sql.DB{"/app/data-dev.sqlite": db, "/app/empty.sqlite3": liteFile(t, "")}}

	rep := prepareLite(t, sys)

	require.NotNil(t, rep.SQLite)
	assert.Equal(t, "/app/data-dev.sqlite", rep.SQLite.File)
	assert.Contains(t, rep.SQLite.Why, "only SQLite file with tables under /app")
	assert.Equal(t, 6, count(t, db, "boards_board"))
}

// Two candidate files are never a guess: nothing is written and the report says why.
func TestSQLiteAmbiguousFilesAreSkippedWithAWarning(t *testing.T) {
	a, b := liteFile(t, boardsSchema), liteFile(t, boardsSchema)
	sys := &liteSystem{probe: "PWD=/app\nTOOL=python3\n", search: []string{"/app/a.db", "/app/b.db"},
		files: map[string]*sql.DB{"/app/a.db": a, "/app/b.db": b}}

	rep := prepareLite(t, sys)

	assert.Nil(t, rep.Synthetic)
	assert.Nil(t, rep.SQLite)
	require.Len(t, rep.Warnings, 1)
	assert.Contains(t, rep.Warnings[0], "/app/a.db, /app/b.db")
	assert.Zero(t, count(t, a, "boards_board"))
	assert.Zero(t, count(t, b, "boards_board"))
}

func TestSQLiteWithoutClientOrFileIsAWarning(t *testing.T) {
	rep := prepareLite(t, &liteSystem{probe: "DATABASE_URL=sqlite:////app/db.sqlite3\nPWD=/app\n"})
	require.Len(t, rep.Warnings, 1)
	assert.Contains(t, rep.Warnings[0], "no sqlite3 or python3 in app")

	rep = prepareLite(t, &liteSystem{probe: "PWD=/app\nTOOL=python3\n"})
	require.Len(t, rep.Warnings, 1)
	assert.Contains(t, rep.Warnings[0],
		"no database service with tables and no SQLite file with tables in app under /app")
	assert.Nil(t, rep.Synthetic)
}

// serviceSystem has a database service that the application does not use: it answers every query with no rows.
type serviceSystem struct{ *liteSystem }

func (s serviceSystem) Exec(ctx context.Context, comp string, env map[string]string, cmd ...string) (string, error) {
	if comp == "db" {
		return "", nil
	}
	return s.liteSystem.Exec(ctx, comp, env, cmd...)
}

// T-DAT-03.1 with a database service without tables: the application keeps its data in SQLite (flasky declares MySQL
// for production only), so the rows go to that file.
func TestDAT03_1_UnusedDatabaseServiceFallsBackToSQLite(t *testing.T) {
	db := liteFile(t, boardsSchema)
	sys := serviceSystem{&liteSystem{probe: "PWD=/app\nTOOL=python3\n", search: []string{"/app/data.sqlite"},
		files: map[string]*sql.DB{"/app/data.sqlite": db}}}

	rep, err := seed.New(seed.Deps{}).Prepare(context.Background(), seed.Input{System: sys, SrcDir: t.TempDir(),
		Database:  &seed.Database{Service: "db", Engine: "mysql"},
		Synthetic: &seed.Synthetic{Seed: 5, Lang: "en", Rows: 6}})

	require.NoError(t, err)
	require.NotNil(t, rep.SQLite)
	assert.Equal(t, "/app/data.sqlite", rep.SQLite.File)
	assert.Equal(t, 6, count(t, db, "boards_topic"))
}
