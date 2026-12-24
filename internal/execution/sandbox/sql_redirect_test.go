package sandbox

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/execution/recipe"
)

func sqlRecipe(t *testing.T, engine string) recipe.Recipe {
	t.Helper()
	db, ok := DatabaseService(engine)
	require.True(t, ok)
	return recipe.Recipe{Services: []recipe.Service{db}, Components: []recipe.Component{
		{Name: "app", Language: "python", Port: 5000}, {Name: "api", Language: "javascript", Port: 3000},
		{Name: "old", Language: "php", Port: 80}},
		Processes: []recipe.Process{{Name: "worker", Component: "app", Command: "celery"}}}
}

// CA-DAT-01.3: the address of a SQL database written in the code of a Python or Node application goes to the sandbox
// too. Each hook is loaded in its components and their processes, with what the project gives to the language kept.
func TestDAT01_3_SQLAddressInTheCodeGoesToTheSandbox(t *testing.T) {
	rc := sqlRecipe(t, "mysql")
	env := map[string]map[string]string{"app": {"PYTHONPATH": "/app/src"},
		"api": {"NODE_OPTIONS": "--no-warnings"}, "old": {}}
	dir := t.TempDir()

	require.NoError(t, redirectSQL(rc, dir, env))
	out, err := RenderRecipe("p", "r", rc, env)
	require.NoError(t, err)

	const url = "mysql://sandbox:sandbox@db:3306/app"
	assert.Equal(t, map[string]string{"PYTHONPATH": "/etc/bunji/python:/app/src", "BUNJI_SQL_URL": url}, env["app"])
	assert.Equal(t, map[string]string{"NODE_OPTIONS": "--no-warnings --require /etc/bunji/sql-redirect.cjs",
		"BUNJI_SQL_URL": url}, env["api"])
	assert.Empty(t, env["old"])
	services := parseServices(t, out)
	mount := []string{"./sql_redirect.py:/etc/bunji/python/sitecustomize.py:ro"}
	assert.Equal(t, mount, services["app"].Volumes)
	assert.Equal(t, mount, services["worker"].Volumes)
	assert.Equal(t, []string{"./sql-redirect.cjs:/etc/bunji/sql-redirect.cjs:ro"}, services["api"].Volumes)
	assert.Empty(t, services["old"].Volumes)
	for _, name := range []string{sqlPythonName, sqlNodeName} {
		info, err := os.Stat(filepath.Join(dir, name))
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0o644), info.Mode().Perm(), name)
	}
}

// CA-DAT-01.3: an application with a SQL database and MongoDB loads the hooks of both, and the container that mounts
// none, as the ones of the replica, gets the environment of the project back.
func TestDAT01_3_BothHooksTogether(t *testing.T) {
	rc := sqlRecipe(t, "postgresql")
	rc.Services = append(rc.Services, MongoService(MongoName))
	given := map[string]string{"NODE_OPTIONS": "--no-warnings"}
	env := map[string]map[string]string{"app": {"PYTHONPATH": "/app/src"}, "api": {"NODE_OPTIONS": "--no-warnings"},
		"old": {"A": "b"}}

	require.NoError(t, redirectMongo(rc, t.TempDir(), env))
	require.NoError(t, redirectSQL(rc, t.TempDir(), env))

	assert.Equal(t, "--no-warnings --require /etc/bunji/mongo-redirect.cjs --require /etc/bunji/sql-redirect.cjs",
		env["api"]["NODE_OPTIONS"])
	assert.Len(t, hookVolumes(env["api"]), 2)
	assert.Equal(t, given, WithoutHooks(env["api"]))
	assert.Equal(t, map[string]string{"PYTHONPATH": "/app/src"}, WithoutHooks(env["app"]))
	assert.Equal(t, map[string]string{"A": "b"}, WithoutHooks(env["old"]))
	assert.Contains(t, env["app"], "BUNJI_SQL_URL", "the given environment does not change")
}

// Without a SQL database in the recipe nothing changes.
func TestDAT01_3_NoHookWithoutSQL(t *testing.T) {
	rc := sqlRecipe(t, "mysql")
	rc.Services = []recipe.Service{MongoService(DBService)}
	env := map[string]map[string]string{"app": {}, "api": {}, "old": {}}

	require.NoError(t, redirectSQL(rc, t.TempDir(), env))

	assert.Empty(t, env["app"])
	assert.Empty(t, env["api"])
}

// fakeDrivers are modules with the shape of the real drivers that print what reaches them.
var fakeDrivers = map[string]string{
	"pymysql/__init__.py": "from .connections import Connection\nconnect = Connection\n",
	"pymysql/connections.py": "class Connection:\n" +
		"    def __init__(self, host=None, user=None, password='', database=None, port=0, unix_socket=None, " +
		"charset='', db=None, ssl=None):\n" +
		"        print(host, user, password, database or db, port, unix_socket, charset, ssl)\n",
	"psycopg2/__init__.py": "def _connect(dsn): print(dsn)\ndef connect(dsn): return _connect(dsn)\n",
	"own/sitecustomize.py": "print('sitecustomize of the project')\n",
	"node_modules/mysql2/index.js": "exports.createConnection = (o) => " +
		"{ const c = new (require('./lib/connection_config'))(o); " +
		"console.log(c.host, c.user, c.database, c.charset); }",
	"node_modules/mysql2/lib/connection_config.js": "module.exports = class { constructor(o) " +
		"{ if (typeof o === 'string') o = { host: o }; Object.assign(this, o); } };",
}

// CA-DAT-01.3: the hooks change only the address, whatever the way to write it, only for the drivers of the engine of
// the sandbox, and leave the sitecustomize of the project working.
func TestDAT01_3_HooksChangeTheAddress(t *testing.T) {
	dir := t.TempDir()
	write := func(name, text string) {
		path := filepath.Join(dir, filepath.FromSlash(name))
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o750))
		require.NoError(t, os.WriteFile(path, []byte(text), 0o600))
	}
	for name, text := range fakeDrivers {
		write(name, text)
	}
	write("hook/sitecustomize.py", string(sqlPythonHook))
	write("hook/sql.cjs", string(sqlNodeHook))
	for _, c := range []struct{ tool, code, want string }{
		{"python3", "import pymysql; pymysql.connect(host='localhost', user='root', db='shop', charset='utf8', ssl={})",
			"sitecustomize of the project\ndb sandbox sandbox app 3306 None utf8 None\n"},
		{"python3", "import pymysql; pymysql.connect('localhost', 'root', '1', 'shop', 3307, '/tmp/s')",
			"sitecustomize of the project\ndb sandbox sandbox app 3306 None  None\n"},
		{"python3", "import psycopg2; psycopg2.connect('host=localhost')",
			"sitecustomize of the project\nhost=localhost\n"},
		{"node", "require('mysql2').createConnection({host: 'localhost', user: 'root', charset: 'utf8'})",
			"db sandbox app utf8\n"},
		{"node", "require('mysql2').createConnection('mysql://root@localhost/x')", "db sandbox app undefined\n"},
	} {
		tool, err := exec.LookPath(c.tool)
		if err != nil {
			t.Logf("%s is not installed", c.tool)
			continue
		}
		args := []string{"-c", c.code}
		if c.tool == "node" {
			args = []string{"--require", filepath.Join(dir, "hook", "sql.cjs"), "-e", c.code}
		}
		cmd := exec.CommandContext(t.Context(), tool, args...)
		cmd.Dir = dir
		cmd.Env = []string{"BUNJI_SQL_URL=mysql://sandbox:sandbox@db:3306/app", "PATH=" + os.Getenv("PATH"),
			"PYTHONPATH=" + filepath.Join(dir, "hook") + ":" + filepath.Join(dir, "own"), "PYTHONDONTWRITEBYTECODE=1"}
		out, err := cmd.CombinedOutput()
		require.NoError(t, err, string(out))
		assert.Equal(t, c.want, string(out), c.code)
	}
}

// CA-DAT-01.3: a Node application that chooses its database with a sentence, or names it before its tables, uses the
// one of the sandbox, and mongoose 4, which makes its server from a host and a port, reaches its MongoDB.
func TestDAT01_3_NodeSentencesAndOldMongoose(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	dir := t.TempDir()
	for name, text := range map[string]string{
		"sql.cjs": string(sqlNodeHook), "mongo.cjs": string(mongoHook),
		"node_modules/mysql/lib/Connection.js": "function C() {}\nmodule.exports = C;\n" +
			"C.prototype.query = function (sql) { console.log(typeof sql === 'string' ? sql : sql.sql); };",
		"node_modules/mongodb/index.js": "exports.Server = function Server(host, port, options) " +
			"{ console.log(host, port, options); };",
	} {
		path := filepath.Join(dir, filepath.FromSlash(name))
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o750))
		require.NoError(t, os.WriteFile(path, []byte(text), 0o600))
	}
	const code = "const c = new (require('mysql/lib/Connection'))(); c.query('CREATE DATABASE IF NOT EXISTS shop'); " +
		"c.query('use `shop`;'); c.query('SELECT * FROM shop.users WHERE a = \"shop.x\"'); " +
		"c.query({sql: 'INSERT INTO `shop`.`users` VALUES (1)'}); " +
		"new (require('mongodb').Server)('localhost', 27017, 'auto')"
	cmd := exec.CommandContext(t.Context(), node, "--require", filepath.Join(dir, "sql.cjs"), "--require",
		filepath.Join(dir, "mongo.cjs"), "-e", code)
	cmd.Dir = dir
	cmd.Env = []string{"BUNJI_SQL_URL=mysql://sandbox:sandbox@db:3306/app", "BUNJI_MONGO_URI=mongodb://mongo:27018/app"}

	out, err := cmd.CombinedOutput()

	require.NoError(t, err, string(out))
	assert.Equal(t, "DO 0\nUSE `app`\nSELECT * FROM users WHERE a = \"shop.x\"\nINSERT INTO `users` VALUES (1)\n"+
		"mongo 27018 auto\n", string(out))
}

// CA-DAT-01.3: the questions of a Node application about the tables of its database are about the ones of the sandbox.
func TestDAT01_3_NodeCatalog(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	dir := t.TempDir()
	for name, text := range map[string]string{"sql.cjs": string(sqlNodeHook),
		"node_modules/mysql/lib/Connection.js": "function C() {}\nmodule.exports = C;\n" +
			"C.prototype.query = function (sql) { console.log(sql); };",
	} {
		path := filepath.Join(dir, filepath.FromSlash(name))
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o750))
		require.NoError(t, os.WriteFile(path, []byte(text), 0o600))
	}
	const code = "const c = new (require('mysql/lib/Connection'))(); c.query('USE shop'); " +
		"c.query('SHOW TABLES FROM shop LIKE \"shop\"'); c.query('show columns from shop from `shop`'); " +
		"c.query('SELECT 1 FROM information_schema.tables WHERE table_schema = \"shop\"'); " +
		"c.query('SHOW TABLES IN shops')"
	cmd := exec.CommandContext(t.Context(), node, "--require", filepath.Join(dir, "sql.cjs"), "-e", code)
	cmd.Dir = dir
	cmd.Env = []string{"BUNJI_SQL_URL=mysql://sandbox:sandbox@db:3306/app"}

	out, err := cmd.CombinedOutput()

	require.NoError(t, err, string(out))
	assert.Equal(t, "USE `app`\nSHOW TABLES FROM `app` LIKE \"shop\"\nshow columns from shop from `app`\n"+
		"SELECT 1 FROM information_schema.tables WHERE table_schema = \"app\"\nSHOW TABLES IN shops\n", string(out))
}
