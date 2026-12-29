package stack_test

import (
	"context"
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/analysis"
	"github.com/camtordev/bunji/internal/analysis/stack"
)

// HU-ANA-01, CA-ANA-01.1, CA-ANA-01.3: a PHP project without composer.json is recognized by its first page, and its
// code says its database.
func TestANA01_1_PHPWithoutComposer(t *testing.T) {
	const page, connect = "<?php require 'db.php'; ?><html>",
		"<?php $c = mysqli_connect('localhost', 'root', '', 'shop');"
	for name, c := range map[string]struct {
		files              map[string]string
		path, evidence, db string
	}{
		"root": {map[string]string{"index.php": page, "db.php": connect}, ".", "index.php", "mysql"},
		"subfolder": {map[string]string{"src/index.php": page, "src/admin/index.php": page, "src/db.php": connect,
			"db/x.sql": ""}, ".", "src/index.php", "mysql"},
		"pdo in includes": {map[string]string{"public/index.php": page, "backup/index.php": page,
			"includes/config.php": `<?php $d = new PDO("pgsql:host=localhost");`}, ".", "public/index.php",
			"postgresql"},
		"index.html": {map[string]string{"index.html": "<form action='login.php'>", "login.php": connect}, ".",
			"index.html", "mysql"},
		"no index": {map[string]string{"site/login.php": page, "site/server.php": connect}, ".", "site/login.php",
			"mysql"},
		"guard of a folder": {map[string]string{"index.php": "<?php // silence is golden\n", "shop/index.php": page,
			"shop/db.php": "<?php class Db extends mysqli {}"}, ".", "shop/index.php", "mysql"},
		"login without code": {map[string]string{"admin/login.php": "<html><form action='includes/login.php'>",
			"admin/includes/login.php": connect}, ".", "admin/login.php", "mysql"},
		"library next to the pages": {map[string]string{"Old shop/index.php": page, "Old shop/db.php": connect,
			"Shop/index.php": page, "Shop/dompdf/composer.json": `{"name":"dompdf/dompdf","type":"library"}`}, ".",
			"Old shop/index.php", "mysql"},
		"tools and libraries": {map[string]string{"index.php": page, "db.php": connect,
			"package.json":            `{"scripts":{"css":"sass"}}`,
			"PHPMailer/composer.json": `{"name":"phpmailer/phpmailer"}`,
			"plugins/x/package.json":  `{"main":"x.js"}`}, ".",
			"index.php", "mysql"},
	} {
		rep := detect(t, project(t, c.files))
		require.Len(t, rep.Components, 1, name)
		got := rep.Components[0]
		assert.Equal(t, []string{"php", analysis.KindBackend, c.path, c.evidence},
			[]string{got.Language, got.Kind, got.Path, got.Evidence}, name)
		require.Len(t, rep.Databases, 1, name)
		assert.Equal(t, c.db, rep.Databases[0].Engine, name)
	}

	// Next to a frontend it is the folder of the pages.
	rep := detect(t, project(t, map[string]string{"api/index.php": page, "api/db.php": connect,
		"client/package.json": `{"private":true,"scripts":{"start":"x"},"dependencies":{"react":"18"}}`}))
	assert.Equal(t, []string{"client", "api"}, paths(rep))
}

// HU-ANA-01, CA-ANA-01.1: a PHP page of a project of another server, or of a static site, is not an application.
func TestANA01_1_PagesThatAreNotAPHPProject(t *testing.T) {
	for name, c := range map[string]struct {
		files    map[string]string
		language string
	}{
		"express": {map[string]string{"package.json": `{"dependencies":{"express":"4"}}`,
			"public/index.php": "<?php echo 1;"},
			"javascript"},
		"static": {map[string]string{"index.html": "<p>", "docs/index.php": "<?php echo 1;"}, "static"},
	} {
		rep := detect(t, project(t, c.files))
		require.Len(t, rep.Components, 1, name)
		assert.Equal(t, c.language, rep.Components[0].Language, name)
	}
}

// HU-EJE-02: the pages say their first one, the PHP of the dump of the author and what the code uses, not what is in
// its comments.
func TestEJE02_PHPPages(t *testing.T) {
	pages, err := stack.ReadPHPPages(context.Background(), project(t, map[string]string{
		"web/index.php": "<?php // old()\nnew_one();", "shop.sql": "-- phpMyAdmin SQL Dump\n-- PHP Version: 8.1.6\n"}))
	require.NoError(t, err)

	assert.Equal(t, "web/index.php", pages.First)
	assert.Equal(t, "8.1", pages.Dumped)
	assert.True(t, pages.Shows(regexp.MustCompile(`new_one`)))
	assert.False(t, pages.Shows(regexp.MustCompile(`old`)))
}
