//go:build integration

package seed_test

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/execution/sandbox"
	"github.com/camtordev/bunji/internal/seed"
)

// dbApp runs every command in the container of the database, the only one these tests need.
type dbApp struct{ dockerApp }

func (dbApp) WebFramework() string { return "spring" }

// startDatabase starts the database service of the sandbox and waits until it accepts connections.
func startDatabase(t *testing.T, engine string) dbApp {
	t.Helper()
	svc, ok := sandbox.DatabaseService(engine)
	require.True(t, ok)
	args := []string{"run", "-d", "--rm", "--label", "bunji.run=test-seed-dump"}
	for k, v := range svc.Env {
		args = append(args, "-e", k+"="+v)
	}
	id := docker(t, append(args, svc.Image)...)
	t.Cleanup(func() { _ = exec.Command("docker", "rm", "-f", "-v", id).Run() })
	app := dbApp{dockerApp{id: id}}
	require.Eventually(t, func() bool {
		// The first server of the image, which only prepares the database, does not listen on the network.
		check := []string{"psql", "-h", "127.0.0.1", "-U", sandbox.DBUser, "-d", sandbox.DBName, "-c", "select 1"}
		if engine == sandbox.EngineMySQL {
			check = []string{"mysql", "-h127.0.0.1", "-u" + sandbox.DBUser, "-p" + sandbox.DBPassword, "-e", "select 1"}
		}
		_, err := app.Exec(context.Background(), "", map[string]string{"PGPASSWORD": sandbox.DBPassword}, check...)
		return err == nil
	}, 2*time.Minute, time.Second)
	return app
}

func writeSQL(t *testing.T, files map[string]string) string {
	t.Helper()
	src := t.TempDir()
	for name, text := range files {
		path := filepath.Join(src, filepath.FromSlash(name))
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o750))
		require.NoError(t, os.WriteFile(path, []byte(text), 0o600))
	}
	return src
}

const mysqlDump = "/*!40101 SET NAMES utf8 */;\n" +
	"CREATE DATABASE /*!32312 IF NOT EXISTS*/ `shop` /*!40100 DEFAULT CHARACTER SET utf8 */;\nUSE `shop`;\n" +
	"SET AUTOCOMMIT = 0;\nSTART TRANSACTION;\n" +
	"DROP TABLE IF EXISTS `shop`.`item`;\n" +
	"CREATE TABLE `shop`.`item` (id INT AUTO_INCREMENT PRIMARY KEY, kind_id INT, name VARCHAR(60) COMMENT 'a; b',\n" +
	"  at DATETIME DEFAULT '0000-00-00 00:00:00',\n" +
	"  FOREIGN KEY (kind_id) REFERENCES `shop`.`kind` (id)) ENGINE=InnoDB;\n" +
	"INSERT INTO `nowhere` VALUES (1);\n" +
	"INSERT INTO item VALUES (1, 1, 'it''s; `shop`.`x` \\\\! ñ 博客', '0000-00-00 00:00:00');\n" +
	"\\! touch /tmp/escaped\nINSERT INTO `mysql`.`user` VALUES (1);\n" +
	"CREATE TABLE kind (id INT PRIMARY KEY, name VARCHAR(20)) ENGINE=InnoDB;\nINSERT INTO kind VALUES (1, 'tool');\n" +
	"DELIMITER $$\nCREATE DEFINER=`root`@`localhost` TRIGGER `up` BEFORE INSERT ON `shop`.`item` FOR EACH ROW BEGIN\n" +
	"  SET NEW.name = UPPER(NEW.name); SET NEW.kind_id = 1;\nEND$$\nDELIMITER ;\n" +
	"INSERT INTO item (name) VALUES ('later');\n" +
	"CREATE DEFINER=`root`@`localhost` SQL SECURITY DEFINER VIEW `v` AS\n" +
	"SELECT `shop`.`item`.`id` AS `id` FROM `shop`.`item`;\n" +
	"GRANT ALL ON *.* TO 'x'@'%';\n"

// CA-DAT-01.1 on a real MySQL: a project without migrations gets its tables and rows from its SQL file. Whatever the
// file calls its database, everything lands in the one of the sandbox, and a statement that fails loses nothing else.
func TestDAT01_1_SQLFileOfTheProjectOnMySQL(t *testing.T) {
	sys := startDatabase(t, sandbox.EngineMySQL)
	var long strings.Builder
	for i := range 40000 { // with text that does not compress, more than one command line can carry
		sum := sha256.Sum256([]byte(strconv.Itoa(i)))
		fmt.Fprintf(&long, "INSERT INTO kind VALUES (%d, '%x');\n", i+2, sum[:10])
	}
	src := writeSQL(t, map[string]string{"doc/shop.sql": mysqlDump + long.String()})
	db := &seed.Database{Service: "db", Engine: sandbox.EngineMySQL}

	rep, err := seed.New(seed.Deps{}).Prepare(ctx(t), seed.Input{System: sys, SrcDir: src, Database: db})

	require.NoError(t, err)
	require.NotNil(t, rep.Dump, "%v", rep.Warnings)
	assert.Equal(t, []string{"doc/shop.sql"}, rep.Dump.Files)
	assert.Equal(t, 3, rep.Dump.Tables, "%v", rep.Warnings)
	assert.Equal(t, 2, rep.Dump.Failed, "%v", rep.Warnings)
	query := func(sql string) string {
		out, err := sys.Exec(ctx(t), "", map[string]string{"MYSQL_PWD": sandbox.DBPassword}, "mysql", "-N", "-B",
			"--default-character-set=utf8mb4", "-uroot", sandbox.DBName, "-e", sql)
		require.NoError(t, err, out)
		return strings.TrimSpace(out)
	}
	assert.Equal(t, "it's; `shop`.`x` \\\\! ñ 博客", query("SELECT name FROM item WHERE id = 1"))
	assert.Equal(t, "LATER", query("SELECT name FROM item WHERE id = 2"), "the trigger works")
	assert.Equal(t, "40001", query("SELECT COUNT(*) FROM kind"))
	assert.Equal(t, "2", query("SELECT COUNT(*) FROM v"))
	assert.Equal(t, "0", query("SELECT COUNT(*) FROM information_schema.schemata WHERE schema_name = 'shop'"))
	_, err = sys.Exec(ctx(t), "", nil, "test", "-e", "/tmp/escaped")
	require.Error(t, err, "a command of the client does not run")

	again, err := seed.New(seed.Deps{}).Prepare(ctx(t), seed.Input{System: sys, SrcDir: src, Database: db})
	require.NoError(t, err)
	assert.Nil(t, again.Dump, "a database with tables stays as it is")
}

const postgresDump = `\connect shop
SET search_path = public;
BEGIN;
CREATE EXTENSION IF NOT EXISTS plpgsql;
CREATE TABLE public.item (id integer NOT NULL, kind_id integer, name character varying(60));
ALTER TABLE public.item OWNER TO shopkeeper;
CREATE SEQUENCE public.item_id_seq START WITH 1;
SELECT missing_function();
COPY public.item (id, kind_id, name) FROM stdin;
1	1	one; two
2	\N	\\! three
\.
CREATE TABLE kind (id serial PRIMARY KEY, name text);
INSERT INTO kind (name) VALUES ('C:\'), ('x');
CREATE FUNCTION up() RETURNS trigger LANGUAGE plpgsql AS $f$
BEGIN NEW.name := upper(NEW.name); RETURN NEW; END; $f$;
CREATE TRIGGER up BEFORE INSERT ON item FOR EACH ROW EXECUTE FUNCTION up();
ALTER TABLE ONLY public.item ADD CONSTRAINT k FOREIGN KEY (kind_id) REFERENCES public.kind(id);
SELECT pg_catalog.setval('public.item_id_seq', 2, true);
CREATE DATABASE elsewhere;
COPY kind TO '/tmp/escaped';
\! touch /tmp/escaped
COMMIT;
`

// CA-DAT-01.1 on a real PostgreSQL, with what pg_dump writes: COPY, owners that do not exist and \connect.
func TestDAT01_1_SQLFileOfTheProjectOnPostgres(t *testing.T) {
	sys := startDatabase(t, sandbox.EnginePostgres)
	src := writeSQL(t, map[string]string{"backup.sql": postgresDump})

	rep, err := seed.New(seed.Deps{}).Prepare(ctx(t), seed.Input{System: sys, SrcDir: src,
		Database: &seed.Database{Service: "db", Engine: sandbox.EnginePostgres}})

	require.NoError(t, err)
	require.NotNil(t, rep.Dump, "%v", rep.Warnings)
	assert.Equal(t, 2, rep.Dump.Tables, "%v", rep.Warnings)
	assert.Equal(t, 1, rep.Dump.Failed, "%v", rep.Warnings)
	query := func(sql string) string {
		out, err := sys.Exec(ctx(t), "", nil, "psql", "-U", sandbox.DBUser, "-d", sandbox.DBName, "-At", "-c", sql)
		require.NoError(t, err, out)
		return strings.TrimSpace(out)
	}
	assert.Equal(t, "one; two\n\\! three", query("SELECT name FROM item ORDER BY id"))
	assert.Equal(t, `C:\`, query("SELECT name FROM kind WHERE id = 1"))
	assert.Equal(t, "3", query("SELECT nextval('item_id_seq')"))
	assert.Equal(t, "0", query("SELECT COUNT(*) FROM pg_database WHERE datname IN ('elsewhere', 'shop')"))
	_, err = sys.Exec(ctx(t), "", nil, "test", "-e", "/tmp/escaped")
	require.Error(t, err)
}
