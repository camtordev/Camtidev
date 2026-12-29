package sqldump_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/seed/sqldump"
)

func project(t *testing.T, files map[string]string) string {
	t.Helper()
	src := t.TempDir()
	for name, text := range files {
		path := filepath.Join(src, filepath.FromSlash(name))
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o750))
		require.NoError(t, os.WriteFile(path, []byte(text), 0o600))
	}
	return src
}

func table(names ...string) string {
	var b strings.Builder
	for _, n := range names {
		b.WriteString("CREATE TABLE " + n + " (id INT PRIMARY KEY, name VARCHAR(20));\n")
	}
	return b.String()
}

func rows(names ...string) string {
	var b strings.Builder
	for _, n := range names {
		b.WriteString("INSERT INTO " + n + " VALUES (1, 'a');\n")
	}
	return b.String()
}

// HU-DAT-01 (CA-DAT-01.1): which of the SQL files of a project create its database, and in which order they load.
func TestDAT01_1_FilesThatCreateTheDatabase(t *testing.T) {
	mysql := "CREATE TABLE `a` (id INT AUTO_INCREMENT PRIMARY KEY) ENGINE=InnoDB;"
	postgres := "CREATE TABLE a (id BIGSERIAL PRIMARY KEY, at TIMESTAMPTZ);"
	for name, c := range map[string]struct {
		files  map[string]string
		engine string
		want   []string
	}{
		"one full dump is better than its parts": {files: map[string]string{
			"db/full.sql": table("a", "b") + rows("a", "b"), "db/1-a.sql": table("a"), "db/2-b.sql": table("b"),
			"db/data.sql": rows("a")}, want: []string{"db/full.sql"}},
		"schema and data": {files: map[string]string{"sql/data.sql": rows("b", "a"), "sql/schema.sql": table("a", "b")},
			want: []string{"sql/schema.sql", "sql/data.sql"}},
		"numbered parts": {files: map[string]string{"sql/10-c.sql": table("c"), "sql/2-b.sql": table("b"),
			"sql/1-a.sql": table("a")}, want: []string{"sql/1-a.sql", "sql/2-b.sql", "sql/10-c.sql"}},
		"steps that change the tables": {files: map[string]string{"sql/01-users.sql": table("a"),
			"sql/02-update-users.sql": "ALTER TABLE a ADD is_admin BOOLEAN NOT NULL;", "sql/03-rows.sql": rows("a"),
			"sql/04-alter-z.sql": "ALTER TABLE z ADD b INT;", "sql/05-undo.sql": "ALTER TABLE a DROP is_admin;",
			"sql/alter.sql": "ALTER TABLE a ADD c INT;", "sql/06-update-b.sql": table("b"),
			"other/01-update.sql": "ALTER TABLE a ADD d INT;"},
			want: []string{"sql/01-users.sql", "sql/02-update-users.sql", "sql/03-rows.sql"}},
		"changes of a full dump": {files: map[string]string{"sql/all.sql": table("a"),
			"sql/2-alter.sql": "ALTER TABLE a ADD c INT;"}, want: []string{"sql/all.sql"}},
		"references come first": {files: map[string]string{
			"a.sql": "CREATE TABLE a (b INT REFERENCES b (id));", "b.sql": table("b")},
			want: []string{"b.sql", "a.sql"}},
		"the file that the README names": {files: map[string]string{"README.md": "Import `old/blog.sql` first.",
			"old/blog.sql": table("a", "b"), "blog-v2.sql": table("a", "b", "c")}, want: []string{"old/blog.sql"}},
		"a part that the README names is still a part": {files: map[string]string{"README.md": "See a.sql",
			"a.sql": table("a"), "all.sql": table("a", "b", "c", "d")}, want: []string{"all.sql"}},
		"dialect by contents": {files: map[string]string{"x.sql": mysql, "y.sql": postgres}, engine: "postgresql",
			want: []string{"y.sql"}},
		"dialect by name": {files: map[string]string{"schema-h2.sql": table("a", "b"), "schema-mysql.sql": table("a"),
			"postgres/schema.sql": table("a", "c")}, want: []string{"schema-mysql.sql"}},
		"no file of the engine": {files: map[string]string{"y.sql": postgres,
			"z.sql": "CREATE TABLE [dbo].[a] (id INT IDENTITY(1,1), n NVARCHAR(9))\nGO\n"}},
		"migrations, tests, dependencies and scripts that undo": {files: map[string]string{
			"src/main/resources/db/migration/V1__a.sql": table("a"), "sql/V2__b.sql": table("b"),
			"database/migrations/a.sql": table("a"), "src/test/resources/a.sql": table("a"),
			"node_modules/x/a.sql": table("a"), "vendor/x/a.sql": table("a"), "target/classes/a.sql": table("a"),
			"a.down.sql": table("a"), "drop.sql": "DROP TABLE a;", "upgrade-2.0.sql": table("z"),
			"rows.sql": rows("a")}},
		"a database named test": {files: map[string]string{"test.sql": table("a") + rows("a")},
			want: []string{"test.sql"}},
		"rows for tables that nobody creates": {files: map[string]string{"a.sql": table("a"), "z.sql": rows("z")},
			want: []string{"a.sql"}},
	} {
		t.Run(name, func(t *testing.T) {
			engine := c.engine
			if engine == "" {
				engine = sqldump.EngineMySQL
			}
			var got []string
			for _, f := range sqldump.Find(project(t, c.files), engine) {
				got = append(got, f.Path)
			}
			assert.Equal(t, c.want, got)
		})
	}
}

// HU-DAT-01: a link in the project does not lead to a file outside it.
func TestDAT01_1_LinksAreNotFollowed(t *testing.T) {
	outside := project(t, map[string]string{"secret.sql": table("a")})
	src := t.TempDir()
	require.NoError(t, os.Symlink(filepath.Join(outside, "secret.sql"), filepath.Join(src, "a.sql")))
	assert.Empty(t, sqldump.Find(src, sqldump.EngineMySQL))
}

func script(t *testing.T, engine, text string) string {
	t.Helper()
	files := sqldump.Find(project(t, map[string]string{"dump.sql": text}), engine)
	require.Len(t, files, 1)
	return files[0].Script(engine)
}

// HU-DAT-01 (CA-DAT-01.1): whatever name a file gives its database, the script names none, so everything lands in the
// one of the sandbox. The text of the rows stays as it is.
func TestDAT01_1_ScriptNamesNoDatabase(t *testing.T) {
	out := script(t, sqldump.EngineMySQL, "CREATE DATABASE IF NOT EXISTS shop;\nuse shop\n"+
		"CREATE TABLE `shop`.`a` (id INT);\n"+
		"INSERT INTO shop.a VALUES ('shop.a `shop`.`a`; -- no');\n"+
		"CREATE VIEW v AS SELECT `shop`.`a`.`id` FROM `shop`.`a`;\n"+
		"INSERT INTO other.b VALUES (1);\nUPDATE a SET id = 1.5 WHERE a.id = 2;")
	assert.Contains(t, out, "CREATE TABLE `a` (id INT)")
	assert.Contains(t, out, "INSERT INTO a VALUES ('shop.a `shop`.`a`; -- no')")
	assert.Contains(t, out, "SELECT `a`.`id` FROM `a`")
	assert.Contains(t, out, "INSERT INTO b VALUES (1)")
	assert.Contains(t, out, "UPDATE a SET id = 1.5 WHERE a.id = 2")
	assert.NotContains(t, strings.ToLower(out), "use shop")
	assert.NotContains(t, out, "DATABASE")
}

// HU-DAT-01: a table with the name of its database keeps the columns that carry it.
func TestDAT01_1_TableNamedLikeItsDatabase(t *testing.T) {
	out := script(t, sqldump.EngineMySQL, "USE blog;\nCREATE TABLE blog.blog (id INT);\n"+
		"CREATE VIEW v AS SELECT blog.id FROM blog;")
	assert.Contains(t, out, "CREATE TABLE blog (id INT)")
	assert.Contains(t, out, "SELECT blog.id FROM blog")
}

// HU-DAT-01: what a dump does outside its tables is left out: users, permissions, settings of the server, files,
// transactions that would lose everything after an error, and the commands of the client.
func TestDAT01_1_ScriptOnlyTouchesTheTables(t *testing.T) {
	out := script(t, sqldump.EngineMySQL, "SET AUTOCOMMIT = 0;\nSTART TRANSACTION;\nCREATE TABLE a (id INT);\n"+
		"CREATE USER 'x'@'%';\nGRANT ALL ON *.* TO 'x'@'%';\nSET GLOBAL general_log = 1;\n"+
		"SET @@GLOBAL.GTID_PURGED='x';\n"+
		"LOAD DATA INFILE '/etc/passwd' INTO TABLE a;\nLOCK TABLES `a` WRITE;\n"+
		"source other.sql\n\\! id\nSELECT 1 \\! id\n;\n"+
		"/*!40000 DROP DATABASE `x`*/;\n# note; here\nINSERT INTO a VALUES (1);\nCOMMIT;")
	for _, gone := range []string{"START", "USER", "GRANT", "GLOBAL", "LOAD", "LOCK", "source", `\`, "DROP"} {
		assert.NotContains(t, out, gone)
	}
	assert.Contains(t, out, "INSERT INTO a VALUES (1)")

	out = script(t, sqldump.EnginePostgres, "\\connect x\nBEGIN;\nCREATE TABLE a (id serial);\n"+
		"CREATE ROLE x SUPERUSER;\n"+
		"ALTER TABLE a OWNER TO x;\nCOPY a TO PROGRAM 'id';\nCOPY a FROM '/etc/passwd';\nCREATE DATABASE x;\n"+
		"COPY a (id) FROM stdin;\n7\n\\.\nINSERT INTO a VALUES (8);\nCOMMIT;")
	for _, gone := range []string{"connect", "BEGIN", "ROLE x", "OWNER", "PROGRAM", "passwd", "DATABASE", "COMMIT;"} {
		assert.NotContains(t, out, gone)
	}
	assert.Contains(t, out, "COPY a (id) FROM stdin;\n7\n\\.\nINSERT INTO a VALUES (8);")
}

// HU-DAT-01: the body of a trigger keeps its semicolons, and its owner, which the sandbox does not have, goes away.
func TestDAT01_1_BodiesWithSemicolons(t *testing.T) {
	out := script(t, sqldump.EngineMySQL, "CREATE TABLE a (id INT);\nDELIMITER //\n"+
		"CREATE DEFINER=`root`@`localhost` TRIGGER t BEFORE INSERT ON a FOR EACH ROW BEGIN SET NEW.id = 1; END//\n"+
		"DELIMITER ;\nINSERT INTO a VALUES (1);")
	assert.Contains(t, out, "\nCREATE  TRIGGER t BEFORE INSERT ON a FOR EACH ROW BEGIN SET NEW.id = 1; END\n$bunji$\n")
	assert.Contains(t, out, "DELIMITER ;\nINSERT INTO a VALUES (1)\n;")

	out = script(t, sqldump.EnginePostgres, "CREATE TABLE a (id serial);\n"+
		"CREATE FUNCTION f() RETURNS int LANGUAGE sql "+
		"AS $x$ SELECT 1; COMMIT; $x$;")
	assert.Contains(t, out, "AS $x$ SELECT 1; COMMIT; $x$;\n")
}

// HU-DAT-01: a file that ends in the middle of a string, a comment or a COPY is read to its end and no further.
func TestDAT01_1_CutFiles(t *testing.T) {
	tails := []string{"INSERT INTO a VALUES ('x", "/* x", "INSERT INTO a VALUES ('\\", "\"x", "DELIMITER", "\\",
		"--", "/*!"}
	for _, tail := range tails {
		for _, engine := range []string{sqldump.EngineMySQL, sqldump.EnginePostgres} {
			assert.Contains(t, script(t, engine, "CREATE TABLE a (id INT);\n"+tail), "CREATE TABLE a", tail)
		}
	}
	for _, tail := range []string{"COPY a FROM stdin;\n1", "COPY a FROM stdin;", "$x$ a"} {
		assert.Contains(t, script(t, sqldump.EnginePostgres, "CREATE TABLE a (id INT);\n"+tail), "CREATE TABLE a", tail)
	}
}

// HU-DAT-01 (CA-DAT-01.1): the rows come from the folder that fills more tables, with one file for each, and never from
// a collection of the queries of the application (air-ticket-system).
func TestDAT01_1_FilesOfRows(t *testing.T) {
	paths := func(files map[string]string) []string {
		var out []string
		for _, f := range sqldump.Find(project(t, files), sqldump.EngineMySQL) {
			out = append(out, f.Path)
		}
		return out
	}

	assert.Equal(t, []string{"db/tables.sql", "db/rows/1-a.sql", "db/rows/2-b.sql", "db/rows/3-c.sql"},
		paths(map[string]string{"db/tables.sql": table("a", "b", "c"), "db/rows/1-a.sql": rows("a"),
			"db/rows/2-b.sql": rows("b"), "db/rows/3-c.sql": rows("c"), "db/some.sql": rows("a", "b")}))
	assert.Equal(t, []string{"tables.sql", "a.sql"},
		paths(map[string]string{"tables.sql": table("a", "b"), "a.sql": rows("a"),
			"queries.sql": "SELECT * FROM a;\nSELECT id FROM b;\nINSERT INTO b VALUES ({}, '{}');"}))
}
