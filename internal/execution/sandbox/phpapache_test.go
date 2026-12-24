package sandbox

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/execution/recipe"
)

const railpackPHPPlan = `{"steps":[
 {"name":"packages:image","inputs":[{"image":"dunglas/frankenphp:php8.2.37-trixie"}],"commands":[{"cmd":"apt"}]},
 {"name":"prepare","assets":{"Caddyfile":"x","start-container.sh":"x"},"commands":[
  {"name":"Caddyfile","path":"/Caddyfile"},{"name":"start-container.sh","path":"/start-container.sh"}]},
 {"name":"extensions","commands":[{"cmd":"install-php-extensions curl pdo_mysql"}]},
 {"name":"install:composer","commands":[{"image":"composer:latest","src":"/usr/bin/composer"}]},
 {"name":"build","commands":[{"cmd":"php artisan config:cache"},{"cmd":"npm run build"}]}]}`

type planStep struct {
	Name     string
	Inputs   []map[string]any
	Assets   map[string]string
	Commands []map[string]string
}

func apachePlan(t *testing.T, env map[string]string) map[string]planStep {
	t.Helper()
	text, err := phpOnApache(railpackPHPPlan, env)
	require.NoError(t, err)
	var doc struct{ Steps []planStep }
	require.NoError(t, json.Unmarshal([]byte(text), &doc))
	out := map[string]planStep{}
	for _, s := range doc.Steps {
		out[s.Name] = s
	}
	return out
}

func orders(s planStep) []string {
	var out []string
	for _, c := range s.Commands {
		if c["cmd"] != "" {
			out = append(out, c["cmd"])
		}
	}
	return out
}

// HU-EJE-02, CA-EJE-02.1: the plan of Railpack runs on the official image of PHP, pinned by digest, with Apache at the
// folder of the pages, the extensions and the proxy of MySQL.
func TestEJE02_PlanOnApache(t *testing.T) {
	plan := apachePlan(t, map[string]string{PHPApache: "7.4", PHPRoot: "Front end",
		phpExtensions: "mysqli,pdo_mysql"})

	assert.Regexp(t, `^php:7\.4-apache@sha256:[0-9a-f]{64}$`, plan["packages:image"].Inputs[0]["image"])
	assert.Contains(t, plan["packages:image"].Assets["bunji-sources.list"], "archive.debian.org")
	assert.Equal(t, []string{"apt"}, orders(plan["packages:image"]))
	prepare := plan["prepare"]
	assert.NotContains(t, prepare.Assets, "Caddyfile")
	assert.Contains(t, prepare.Assets[apacheConf],
		"DocumentRoot \"/app/Front end\"\nDirectoryIndex index.php index.html")
	assert.Contains(t, prepare.Assets[apacheConf], "AllowOverride All")
	assert.Contains(t, prepare.Assets[startScript], "exec apache2-foreground")
	assert.Contains(t, prepare.Assets["mysql-proxy.php"], "<?php")
	assert.Equal(t, []string{"install-php-extensions curl mysqli pdo_mysql"}, orders(plan["extensions"]))
	assert.Equal(t, []string{"npm run build", "php " + composerListPath, "chown -R www-data:www-data /app"},
		orders(plan["build"]))
}

// HU-EJE-02: PHP 5.6 gets the old functions of MySQL, which need no package, and the last Composer that it can run.
func TestEJE02_OldestPHP(t *testing.T) {
	plan := apachePlan(t, map[string]string{PHPApache: "5.6", phpExtensions: "gd,mysqli"})

	assert.Empty(t, orders(plan["packages:image"]))
	assert.Equal(t, []string{"docker-php-ext-install mysql mysqli pdo_mysql", "install-php-extensions curl gd"},
		orders(plan["extensions"]))
	assert.Regexp(t, `^composer:2\.2@sha256:`, plan["install:composer"].Commands[0]["image"])
}

// HU-EJE-02: the name of a folder of the project is data, and never adds a line to the configuration of the server.
func TestEJE02_FolderThatCannotBeServed(t *testing.T) {
	for _, env := range []map[string]string{{PHPApache: "7.4", PHPRoot: "a\"\nInclude x"}, {PHPApache: "4.0"}} {
		_, err := phpOnApache(railpackPHPPlan, env)
		assert.Error(t, err)
	}
}

// HU-EJE-02: Composer sees the whole project when it has to list the classes of a folder, as the seeders of Laravel
// before 8.
func TestEJE02_ComposerWithClassmap(t *testing.T) {
	assert.True(t, composerClassmap([]byte(`{"autoload":{"classmap":["database/seeds"]}}`)))
	assert.True(t, composerClassmap([]byte(`{"autoload-dev":{"classmap":["tests"]}}`)))
	assert.False(t, composerClassmap([]byte(`{"autoload":{"psr-4":{"App\\":"app/"}}}`)))
	assert.False(t, composerClassmap(nil))
}

// HU-EJE-02: Railpack is told that the project is PHP only when its pages are where it does not look, with a file out
// of the project.
func TestEJE02_ProviderOfThePages(t *testing.T) {
	src, work := t.TempDir(), t.TempDir()
	req := BuildRequest{Dir: src, WorkDir: work, Env: map[string]string{PHPApache: "7.4"}}
	args, err := phpProvider(req)
	require.NoError(t, err)
	require.Len(t, args, 2)
	assert.FileExists(t, filepath.Join(src, args[1]))
	assert.NoFileExists(t, filepath.Join(src, "railpack.json"))

	require.NoError(t, os.WriteFile(filepath.Join(src, "index.php"), nil, 0o600))
	args, err = phpProvider(req)
	require.NoError(t, err)
	assert.Empty(t, args)
	req.Env = nil
	args, err = phpProvider(req)
	require.NoError(t, err)
	assert.Empty(t, args)
}

// HU-DAT-01, CA-DAT-01.3: the pages reach the MySQL of the sandbox through the proxy, also when they read the host from
// the environment; Laravel reads all of its connection there and keeps the real host.
func TestDAT01_3_AddressOfThePHPProxy(t *testing.T) {
	db, _ := DatabaseService("mysql")
	apache := map[string]string{PHPApache: "7.4"}
	rc := recipe.Recipe{Services: []recipe.Service{db}, Components: []recipe.Component{
		{Name: "pages", Language: "php", BuildEnv: apache},
		{Name: "old", Language: "php", Framework: "laravel", BuildEnv: apache}, {Name: "new", Language: "php"}}}
	env := map[string]map[string]string{"pages": {"DB_HOST": "db", "MYSQL_HOST": "h"}, "old": {"DB_HOST": "db"},
		"new": {}}

	redirectPHP(rc, env)

	const url = "mysql://sandbox:sandbox@db:3306/app"
	assert.Equal(t, map[string]string{phpSQLEnv: url, "DB_HOST": "127.0.0.1", "MYSQL_HOST": "127.0.0.1"}, env["pages"])
	assert.Equal(t, map[string]string{phpSQLEnv: url, "DB_HOST": "db"}, env["old"])
	assert.Empty(t, env["new"])
}

// HU-EJE-06, CA-EJE-06.1: the example of the environment is read under its other names, the usual one first.
func TestEJE06_1_NamesOfTheExampleEnvironment(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "env.example"), []byte("A=1\n"), 0o600))
	vars, err := ReadExample(dir, ".")
	require.NoError(t, err)
	assert.Equal(t, []Var{{Key: "A", Value: "1"}}, vars)

	require.NoError(t, os.WriteFile(filepath.Join(dir, ".env.example"), []byte("A=2\n"), 0o600))
	vars, err = ReadExample(dir, ".")
	require.NoError(t, err)
	assert.Equal(t, []Var{{Key: "A", Value: "2"}}, vars)
}
