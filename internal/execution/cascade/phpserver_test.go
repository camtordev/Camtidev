package cascade

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

// servedBy returns the build variables that both PHP steps of the cascade give to a component with these files.
func servedBy(t *testing.T, framework string, files map[string]string) map[string]string {
	t.Helper()
	src := write(t, t.TempDir(), files)
	rc := recipe.Recipe{Components: []recipe.Component{{Name: "app", Path: ".", Language: "php", Framework: framework}},
		Services: []recipe.Service{{Name: "db", Engine: sandbox.EngineMySQL}}}
	configurePHP(&rc, src)
	servePHP(context.Background(), &rc, src)
	return rc.Components[0].BuildEnv
}

// HU-EJE-02, CA-EJE-02.1: a project of pages runs on Apache with its folder, the drivers of MySQL, the extensions that
// its code uses and the version of PHP that its code or its dump show.
func TestEJE02_PagesOfPHPOnApache(t *testing.T) {
	const connect = "<?php $c = mysqli_connect('localhost', 'root', '', 'shop');"
	for name, c := range map[string]struct {
		files         map[string]string
		version, root string
	}{
		"old code": {map[string]string{"src/index.php": connect, "db/x.sql": "-- PHP Version: 5.6.21\n"}, "7.4",
			"src"},
		"new dump": {map[string]string{"index.php": connect, "x.sql": "-- PHP Version: 8.0.28\n"}, "8.2", ""},
		"new code": {map[string]string{"index.php": connect + "\nif (str_contains($a, 'b')) {}"}, "8.2", ""},
		"match":    {map[string]string{"index.php": connect + "\n$x = match ($a) { 1 => 2 };"}, "8.2", ""},
		"not match": {map[string]string{
			"index.php": connect + "\n$x = $r->match($a); echo '<input readonly name=x>';"}, "7.4", ""},
		"mysql": {map[string]string{"index.php": "<?php mysql_connect('localhost', 'root');"}, "5.6", ""},
		"both": {map[string]string{"index.php": connect, "old.php": "<?php mysql_connect('localhost');"}, "7.4",
			""},
		"composer decides": {map[string]string{"index.php": connect, "composer.json": `{"require":{"php":"^8.3"}}`},
			"8.4", ""},
	} {
		got := servedBy(t, "", c.files)
		assert.Equal(t, c.version, got[sandbox.PHPApache], name)
		assert.Equal(t, c.root, got[sandbox.PHPRoot], name)
		assert.Equal(t, "php@8.2", got[railpackPackages], name)
		assert.Contains(t, got[railpackPHPExtensions], "mysqli,pdo_mysql", name)
	}
	assert.Equal(t, "gd,mysqli,pdo_mysql,zip", servedBy(t, "", map[string]string{
		"index.php": "<?php imagecreatetruecolor(1, 1); new ZipArchive; // bcadd(1, 2)\n"})[railpackPHPExtensions])
}

// HU-EJE-02: Laravel before 8 runs on PHP 7.4 with its locked packages; a newer one, a project whose packages do not
// fit and a framework with its pages in public/ stay on the images of Railpack.
func TestEJE02_LaravelBefore8(t *testing.T) {
	laravel := func(php, constraint, locked string) map[string]string {
		return map[string]string{"public/index.php": "<?php require 'x';",
			"composer.json": `{"require":{"php":"` + php + `","laravel/framework":"` + constraint + `"}}`,
			"composer.lock": `{"packages":[{"name":"laravel/framework","version":"` + locked +
				`","require":{"php":"` + php + `"}}]}`}
	}
	old := servedBy(t, "laravel", laravel("^7.1.3", "5.8.*", "v5.8.11"))
	assert.Equal(t, map[string]string{sandbox.PHPApache: "7.4", sandbox.PHPRoot: "public",
		railpackPackages: "php@8.2", railpackPHPExtensions: "pdo_mysql"}, old)
	assert.Equal(t, "7.4", servedBy(t, "laravel", laravel("^7.2.5|^8.0", "^7.0", "v7.30.4"))[sandbox.PHPApache])

	assert.Empty(t, servedBy(t, "laravel", laravel("^8.0.2", "^9.0", "v9.1.0"))[sandbox.PHPApache])
	assert.Empty(t, servedBy(t, "laravel", laravel("^8.0", "^7.0", "v7.30.4"))[sandbox.PHPApache])
	assert.Empty(t, servedBy(t, "", map[string]string{"public/index.php": "<?php require 'x';",
		"composer.json": `{"require":{"php":"^8.1"}}`})[sandbox.PHPApache])
}

// HU-EJE-02: the server that Heroku adds to a project is in no other image, so the one of the image starts it
// (pingcrm); any other command of the Procfile is kept for Railpack to read.
func TestEJE02_ServerOfHeroku(t *testing.T) {
	for web, want := range map[string]string{"vendor/bin/heroku-php-apache2 public/": "/start-container.sh",
		"php artisan serve --port=$PORT": ""} {
		src := write(t, t.TempDir(), map[string]string{"Procfile": "web: " + web + "\n"})
		rc := recipe.Recipe{Components: []recipe.Component{{Name: "app", Path: ".", Language: "php"}}}
		servePHP(context.Background(), &rc, src)
		assert.Equal(t, want, rc.Components[0].Command, web)
	}
}

// CA-EJE-04.1: the reason that the dev reads is the one of the application, whose log is the last, although it does not
// call it an error, and not the options of the service beside it.
func TestEJE04_1_ReasonOfTheApplication(t *testing.T) {
	assert.Equal(t, "/bin/bash: line 1: vendor/bin/x: No such file or directory", errorLine(
		"--- s3 ---\nJAVA_TOOL_OPTIONS: -XX:+ExitOnOutOfMemoryError\n--- app ---\n"+
			"/bin/bash: line 1: vendor/bin/x: No such file or directory\nbye\n"))
}
