package synth_test

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	_ "modernc.org/sqlite" // A real SQLite engine in process: no network, no container.

	"github.com/camtordev/bunji/internal/seed/synth"
)

// liteDB is a Runner over a real SQLite file. The clients of the seed stage do not enforce foreign keys, as SQLite
// by default; the tests enforce them, so a row that breaks one fails the test.
type liteDB struct{ db *sql.DB }

func openLite(t *testing.T, schema string) liteDB {
	t.Helper()
	return openLiteWith(t, schema, "?_pragma=foreign_keys(1)")
}

func openLiteWith(t *testing.T, schema, params string) liteDB {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "db.sqlite3")+params)
	require.NoError(t, err)
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	_, err = db.Exec(schema)
	require.NoError(t, err)
	return liteDB{db: db}
}

func (l liteDB) Query(ctx context.Context, q string) (string, error) {
	rs, err := l.db.QueryContext(ctx, q)
	if err != nil {
		return "", err
	}
	defer func() { _ = rs.Close() }()
	cols, err := rs.Columns()
	if err != nil {
		return "", err
	}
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

// djangoBoards is the schema django-beginners-guide leaves in db.sqlite3 after migrate, reduced to what matters:
// a unique username, a unique board name, foreign keys to the boards and the users (one only by table name), a
// nullable foreign key, a composite unique index, a positive integer check and the migration history.
const djangoBoards = `
CREATE TABLE "django_migrations" ("id" integer NOT NULL PRIMARY KEY AUTOINCREMENT, "app" varchar(255) NOT NULL,
  "name" varchar(255) NOT NULL, "applied" datetime NOT NULL);
INSERT INTO django_migrations (app, name, applied) VALUES ('boards', '0001_initial', '2025-01-01 00:00:00');
CREATE TABLE "alembic_version" ("version_num" varchar(32) NOT NULL PRIMARY KEY);
CREATE TABLE "auth_user" ("id" integer NOT NULL PRIMARY KEY AUTOINCREMENT, "password" varchar(128) NOT NULL,
  "is_superuser" bool NOT NULL, "username" varchar(150) NOT NULL UNIQUE, "email" varchar(254) NOT NULL,
  "date_joined" datetime NOT NULL);
CREATE TABLE "boards_board" ("id" integer NOT NULL PRIMARY KEY AUTOINCREMENT, "name" varchar(30) NOT NULL UNIQUE,
  "description" varchar(100) NOT NULL);
CREATE TABLE "boards_topic" ("id" integer NOT NULL PRIMARY KEY AUTOINCREMENT, "subject" varchar(255) NOT NULL,
  "last_updated" datetime NOT NULL, "views" integer unsigned NOT NULL CHECK ("views" >= 0),
  "status" varchar(10) NOT NULL CHECK ("status" IN ('open', 'clo(sed')),
  "board_id" integer NOT NULL REFERENCES "boards_board" DEFERRABLE INITIALLY DEFERRED,
  "starter_id" integer NOT NULL REFERENCES "auth_user" ("id") DEFERRABLE INITIALLY DEFERRED);
CREATE TABLE "boards_post" ("id" integer NOT NULL PRIMARY KEY AUTOINCREMENT, "message" text NOT NULL,
  "created_at" datetime NOT NULL, "check_in" varchar(20) NOT NULL,
  "topic_id" integer NOT NULL REFERENCES "boards_topic" ("id") DEFERRABLE INITIALLY DEFERRED,
  "updated_by_id" integer NULL REFERENCES "auth_user" ("id") DEFERRABLE INITIALLY DEFERRED);
CREATE UNIQUE INDEX "post_topic_created" ON "boards_post" ("topic_id", "created_at");
CREATE VIEW "recent_posts" AS SELECT * FROM boards_post;`

// T-DAT-03.1 for SQLite, schema side: sqlite_master and the PRAGMA functions give the columns, keys, uniques and
// checks the generator needs.
func TestDAT03_1_SQLiteSchemaComesFromTheCatalog(t *testing.T) {
	db := openLite(t, djangoBoards)

	s, err := synth.Introspect(context.Background(), db, synth.EngineSQLite, "")

	require.NoError(t, err)
	var names []string
	for _, tb := range s.Tables {
		names = append(names, tb.Name)
	}
	assert.ElementsMatch(t, []string{"django_migrations", "alembic_version", "auth_user", "boards_board",
		"boards_topic", "boards_post"}, names, "no views and no sqlite_ tables")
	user, _ := s.Table("auth_user")
	assert.Equal(t, []string{"id"}, user.PK)
	id, _ := user.Column("id")
	assert.True(t, id.Auto, "INTEGER PRIMARY KEY is the rowid")
	username, _ := user.Column("username")
	assert.Equal(t, synth.Column{Name: "username", Type: "varchar", Len: 150}, *username)
	assert.Equal(t, [][]string{{"username"}}, user.Uniques)
	topic, _ := s.Table("boards_topic")
	assert.ElementsMatch(t, []synth.FK{{Column: "board_id", RefTable: "boards_board", RefColumn: "id"},
		{Column: "starter_id", RefTable: "auth_user", RefColumn: "id"}}, topic.FKs,
		"REFERENCES with only the table points to its primary key")
	views, _ := topic.Column("views")
	require.NotNil(t, views.Min)
	assert.InDelta(t, 0.0, *views.Min, 0)
	status, _ := topic.Column("status")
	assert.Equal(t, []string{"open", "clo(sed"}, status.Enum, "a parenthesis inside a value does not end the check")
	post, _ := s.Table("boards_post")
	assert.Equal(t, [][]string{{"topic_id", "created_at"}}, post.Uniques)
	upd, _ := post.Column("updated_by_id")
	assert.True(t, upd.Nullable)
	checkIn, _ := post.Column("check_in")
	assert.Nil(t, checkIn.Enum, "a column called check_in is not a CHECK")
}

// T-DAT-03.1 and T-DAT-03.5 for SQLite: the rows are accepted with foreign keys enforced, no key points to a missing
// row, and the framework tables are left alone.
func TestDAT03_1_SQLiteAcceptsTheGeneratedRows(t *testing.T) {
	db := openLite(t, djangoBoards)
	ctx := context.Background()

	rep, err := synth.Run(ctx, synth.Config{Engine: synth.EngineSQLite, Runner: db, Seed: 3, Lang: "en", Rows: 25})

	require.NoError(t, err)
	byName := map[string]synth.TableReport{}
	for _, tb := range rep.Tables {
		byName[tb.Name] = tb
	}
	assert.Equal(t, synth.TableReport{Name: "django_migrations", Skipped: true, Reason: synth.ReasonFramework},
		byName["django_migrations"])
	assert.Equal(t, synth.ReasonFramework, byName["alembic_version"].Reason, "an empty migration table stays empty")
	for _, name := range []string{"auth_user", "boards_board", "boards_topic", "boards_post"} {
		assert.Equal(t, 25, byName[name].Rows, name)
		n, err := db.Query(ctx, "SELECT count(*) FROM "+name)
		require.NoError(t, err)
		assert.Equal(t, "25", strings.TrimSpace(n), name)
	}
	n, err := db.Query(ctx, "SELECT count(*) FROM alembic_version")
	require.NoError(t, err)
	assert.Equal(t, "0", strings.TrimSpace(n))
	broken, err := db.Query(ctx, "PRAGMA foreign_key_check")
	require.NoError(t, err)
	assert.Empty(t, broken, "every foreign key points to an existing row")
	flags, err := db.Query(ctx, "SELECT DISTINCT typeof(is_superuser) FROM auth_user")
	require.NoError(t, err)
	assert.Equal(t, "integer", strings.TrimSpace(flags), "booleans are 0 and 1")
	// The rowid moves past the explicit ids by itself: the application can keep inserting.
	_, err = db.Query(ctx, "INSERT INTO boards_board (name, description) VALUES ('new', 'd')")
	assert.NoError(t, err)
}

// T-DAT-03.3 for SQLite: the same seed gives the same rows.
func TestDAT03_3_SQLiteSameSeedSameRows(t *testing.T) {
	dump := func() string {
		db := openLite(t, djangoBoards)
		_, err := synth.Run(context.Background(), synth.Config{Engine: synth.EngineSQLite, Runner: db, Seed: 9})
		require.NoError(t, err)
		var sb strings.Builder
		for _, name := range []string{"auth_user", "boards_board", "boards_topic", "boards_post"} {
			out, err := db.Query(context.Background(), "SELECT * FROM "+name+" ORDER BY id")
			require.NoError(t, err)
			sb.WriteString(out)
		}
		return sb.String()
	}
	first := dump()
	assert.NotEmpty(t, first)
	assert.Equal(t, first, dump())
}

// A table an application can also have keeps its data unless it has the column of the framework's table.
func TestFrameworkTablesNeedTheirMarkerColumn(t *testing.T) {
	db := openLite(t, `CREATE TABLE jobs (id integer PRIMARY KEY, title varchar(80) NOT NULL);
CREATE TABLE sessions (id varchar(40) PRIMARY KEY, payload text NOT NULL, last_activity integer NOT NULL);`)
	rep, err := synth.Run(context.Background(), synth.Config{Engine: synth.EngineSQLite, Runner: db, Seed: 1, Rows: 4})
	require.NoError(t, err)
	assert.Equal(t, []synth.TableReport{{Name: "jobs", Rows: 4},
		{Name: "sessions", Skipped: true, Reason: synth.ReasonFramework}}, rep.Tables)
}

// Django before 2.1.5 on SQLite 3.26 or later leaves foreign keys on "<table>__old"; they point to <table>, which
// the application keeps using, so the detail pages of the children get rows.
func TestForeignKeysOnRenamedDjangoTablesPointToTheTable(t *testing.T) {
	db := openLiteWith(t, `CREATE TABLE boards_topic (id integer PRIMARY KEY AUTOINCREMENT,
  subject varchar(255) NOT NULL);
CREATE TABLE boards_post (id integer PRIMARY KEY AUTOINCREMENT, message text NOT NULL,
  topic_id integer NOT NULL REFERENCES boards_topic__old (id));`, "")
	ctx := context.Background()

	s, err := synth.Introspect(ctx, db, synth.EngineSQLite, "")
	require.NoError(t, err)
	post, _ := s.Table("boards_post")
	assert.Equal(t, []synth.FK{{Column: "topic_id", RefTable: "boards_topic", RefColumn: "id"}}, post.FKs)

	_, err = synth.Run(ctx, synth.Config{Engine: synth.EngineSQLite, Runner: db, Seed: 2, Rows: 8})
	require.NoError(t, err)
	orphans, err := db.Query(ctx, "SELECT count(*) FROM boards_post p LEFT JOIN boards_topic t ON t.id = p.topic_id "+
		"WHERE t.id IS NULL")
	require.NoError(t, err)
	assert.Equal(t, "0", strings.TrimSpace(orphans))
}
