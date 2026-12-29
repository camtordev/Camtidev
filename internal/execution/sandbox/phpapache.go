package sandbox

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/camtordev/bunji/internal/analysis/stack"
	"github.com/camtordev/bunji/internal/execution/recipe"
)

// Build variables, for Bunji and not for Railpack, of a PHP component that runs on the official image with Apache.
// Railpack has images only from PHP 8.2 on, and its server ignores the .htaccess of the projects written for XAMPP.
const (
	// PHPApache is the version of PHP, one of PHPApacheVersions.
	PHPApache = "BUNJI_PHP_APACHE"
	// PHPRoot is the folder of the pages, relative to the component; empty is the component itself.
	PHPRoot = "BUNJI_PHP_ROOT"
	// PHPHome is the page, relative to that folder, that opens a project without one in it.
	PHPHome = "BUNJI_PHP_HOME"
)

// phpSQLEnv gives the proxy of MySQL the address of the database of the sandbox.
const phpSQLEnv = "BUNJI_PHP_SQL_URL"

// phpApacheImages are the official images, pinned by digest.
var phpApacheImages = map[string]string{
	"5.6": "php:5.6-apache@sha256:0a40fd273961b99d8afe69a61a68c73c04bc0caa9de384d3b2dd9e7986eec86d",
	"7.1": "php:7.1-apache@sha256:70eefcf4372b279101259e905996b7733a87688d0b48625af01b55947836bb1f",
	"7.3": "php:7.3-apache@sha256:b9872cd287ef72bc17d45d713aa2742f3d3bcf2503fea2506fd93aa94995219f",
	"7.4": "php:7.4-apache@sha256:c9d7e608f73832673479770d66aacc8100011ec751d1905ff63fae3fe2e0ca6d",
	"8.2": "php:8.2-apache@sha256:39b6852f8389719dabcfc4651ee09e952e8050ff219d7c4ee27b945235a98494",
	"8.4": "php:8.4-apache@sha256:1811802e779f3f1926156ff8d1b299437cc161cd8272c2db0144bb79273fcff9",
}

const (
	// imagePHPInstaller has install-php-extensions, which the images of Railpack bring and the official ones do not.
	imagePHPInstaller = "mlocati/php-extension-installer:2@sha256:" +
		"584fcc217b94a10187367552f6571cd8680ee4bf22bd752f1087a7d55e35e7de"
	// imageOldComposer is the last Composer for PHP before 7.2.5.
	imageOldComposer = "composer:2.2@sha256:de33f26149107ccc91de53c80425c08431a496bee82c8113a1a53c098e0d6194"
	oldestPHP        = "5.6"
)

const bullseye = "deb https://archive.debian.org/debian bullseye main\n" +
	"deb https://archive.debian.org/debian-security bullseye-security main\n"

// archivedDebian are the places of the packages of the images whose Debian has no support any more: the usual server
// still lists them, but it no longer has them. The oldest one has no program for https.
var archivedDebian = map[string]string{
	"5.6": "deb http://archive.debian.org/debian stretch main\n" +
		"deb http://archive.debian.org/debian-security stretch/updates main\n",
	"7.1": "deb http://archive.debian.org/debian buster main\n" +
		"deb http://archive.debian.org/debian-security buster/updates main\n",
	"7.3": bullseye,
	"7.4": bullseye,
}

// aptArchive accepts the lists of an archive, which are past their date.
const aptArchive = "Acquire::Check-Valid-Until \"false\";\n"

// mysqlProxy answers in localhost for the MySQL of the sandbox. The code of these projects has the address, the user
// and the name of the database of its author, and PHP lets nobody change its functions from outside: a program that
// speaks the protocol serves them all, without knowing any of those values.
//
//go:embed mysql-proxy.php
var mysqlProxy string

// Files of the image. The names are the ones of the assets in the plan.
const (
	mysqlProxyPath   = "/usr/local/lib/bunji/mysql-proxy.php"
	composerListPath = "/usr/local/lib/bunji/composer-list.php"
	apacheConf       = "bunji-apache.conf"
	apacheConfPath   = "/etc/apache2/conf-enabled/zz-bunji.conf"
	phpIniExtra      = "bunji-php.ini"
	phpIniPath       = "/usr/local/etc/php/conf.d/zz-bunji.ini"
	startScript      = "start-container.sh"
)

// phpIniText has what XAMPP enables and the ini of Railpack does not.
const phpIniText = "short_open_tag=On\nmysql.default_socket=/tmp/mysql.sock\n" +
	"mysqli.default_socket=/tmp/mysql.sock\npdo_mysql.default_socket=/tmp/mysql.sock\n"

// startApache starts the proxy, prepares an old Laravel and starts Apache. The configuration of Laravel is not cached:
// its versions before 8 cannot cache every route, and a cache of the build would not have the variables of the sandbox.
const startApache = `#!/bin/bash
cd /app
if [ -n "$` + phpSQLEnv + `" ]; then
  (while :; do php ` + mysqlProxyPath + `; sleep 1; done) &
  for i in $(seq 50); do [ -S /tmp/mysql.sock ] && break; sleep 0.1; done
fi
if [ -f artisan ]; then
  php artisan config:clear
  if [ "$RAILPACK_SKIP_MIGRATIONS" != "true" ]; then
    php artisan migrate --force || exit 1
  fi
  php artisan storage:link || true
  chown -R www-data:www-data storage bootstrap/cache
fi
exec apache2-foreground
`

// apacheText returns the configuration of Apache for the pages at root. A file of the project may change it with
// .htaccess, as in XAMPP.
func apacheText(root, home string) string {
	dir := strings.TrimSuffix("/app/"+root, "/")
	redirect := ""
	if home != "" {
		redirect = "RedirectMatch 302 \"^/$\" \"/" + home + "\"\n"
	}
	return redirect + "Listen ${PORT}\nServerName localhost\nDocumentRoot \"" + dir + "\"\n" +
		"DirectoryIndex " + strings.Join(stack.FirstPages, " ") + "\n" +
		"<Directory /app>\n  Options FollowSymLinks\n  AllowOverride All\n  Require all granted\n</Directory>\n" +
		"<FilesMatch \"^\\.\">\n  Require all denied\n</FilesMatch>\n" +
		"<DirectoryMatch \"/\\.git\">\n  Require all denied\n</DirectoryMatch>\n"
}

// apacheSetup are the orders that adapt the image: the port of the sandbox, the modules that .htaccess uses and the
// site of the image, which has another folder.
var apacheSetup = []string{
	"cp /dev/null /etc/apache2/ports.conf",
	"a2enmod rewrite headers expires",
	"a2dissite 000-default",
	"mkdir -p /usr/local/lib/bunji",
}

// phpExtensions are the extensions added to the ones that Railpack finds in composer.json.
const phpExtensions = "RAILPACK_PHP_EXTENSIONS"

// phpOnApache changes a plan of Railpack so that the component runs on the official image that env asks for: the image,
// its extensions, the server and the start script. The rest, such as Composer or Node, stays.
func phpOnApache(plan string, env map[string]string) (string, error) {
	version, root := env[PHPApache], env[PHPRoot]
	image, ok := phpApacheImages[version]
	if !ok {
		return "", fmt.Errorf("sandbox: no image of PHP %s with Apache", version)
	}
	if strings.ContainsAny(root+env[PHPHome], "\"\\\n$") {
		return "", fmt.Errorf("sandbox: the folder of the pages %q cannot be served", root)
	}
	var doc map[string]any
	if err := json.Unmarshal([]byte(plan), &doc); err != nil {
		return "", fmt.Errorf("sandbox: read the build plan: %w", err)
	}
	steps, _ := doc["steps"].([]any)
	for _, s := range steps {
		step, _ := s.(map[string]any)
		switch step["name"] {
		case "packages:image":
			step["inputs"] = []any{map[string]any{"image": image}}
			useArchive(step, version)
		case "prepare":
			prepareApache(step, root, env[PHPHome])
		case "extensions":
			installExtensions(step, version, env[phpExtensions])
		case "install:composer":
			if version == oldestPHP || version == "7.1" {
				useImage(step, "composer:latest", imageOldComposer)
			}
		case "build":
			finishApache(step)
		}
	}
	out, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return "", fmt.Errorf("sandbox: encode the build plan: %w", err)
	}
	return string(out), nil
}

// useArchive makes an old image take its packages from the archive of Debian. The oldest one goes without the tools of
// Railpack, which only Composer needs: its pages hardly ever have packages.
func useArchive(step map[string]any, version string) {
	sources, old := archivedDebian[version]
	if !old {
		return
	}
	commands := commandsOf(step)
	if version == oldestPHP {
		commands = nil
	}
	step["assets"] = map[string]any{"bunji-sources.list": sources, "bunji-apt.conf": aptArchive}
	step["commands"] = append([]any{fileCommand("bunji-sources.list", "/etc/apt/sources.list"),
		fileCommand("bunji-apt.conf", "/etc/apt/apt.conf.d/99-bunji")}, commands...)
}

// prepareApache leaves in the image the files of Bunji in place of the ones of the other server.
func prepareApache(step map[string]any, root, home string) {
	assets, _ := step["assets"].(map[string]any)
	if assets == nil {
		assets = map[string]any{}
		step["assets"] = assets
	}
	delete(assets, "Caddyfile")
	assets[startScript], assets[apacheConf], assets[phpIniExtra] = startApache, apacheText(root, home), phpIniText
	assets["mysql-proxy.php"], assets["composer-list.php"] = mysqlProxy, composerList
	commands := slices.DeleteFunc(commandsOf(step), func(c any) bool {
		m, _ := c.(map[string]any)
		return m["name"] == "Caddyfile"
	})
	for _, order := range apacheSetup {
		commands = append(commands, map[string]any{"cmd": order})
	}
	step["commands"] = append(commands, fileCommand(apacheConf, apacheConfPath),
		fileCommand(phpIniExtra, phpIniPath), fileCommand("mysql-proxy.php", mysqlProxyPath),
		fileCommand("composer-list.php", composerListPath))
}

// nativeExtensions are the ones that the oldest image compiles without any package.
var nativeExtensions = []string{"mysql", "mysqli", "pdo_mysql"}

// installExtensions installs the extensions of the plan and the wanted ones, which Railpack leaves out of a project
// without composer.json, and adds the old one of MySQL to the oldest image.
func installExtensions(step map[string]any, version, wanted string) {
	const program = "/usr/bin/install-php-extensions"
	const order = "install-php-extensions "
	names := strings.FieldsFunc(wanted, func(r rune) bool { return r == ',' || r == ' ' })
	commands := slices.DeleteFunc(commandsOf(step), func(c any) bool {
		m, _ := c.(map[string]any)
		cmd, _ := m["cmd"].(string)
		planned, ok := strings.CutPrefix(cmd, order)
		names = append(names, strings.Fields(planned)...)
		return ok
	})
	if version == oldestPHP {
		native := "docker-php-ext-install " + strings.Join(nativeExtensions, " ")
		commands = append(commands, map[string]any{"cmd": native})
		names = slices.DeleteFunc(names, func(name string) bool { return slices.Contains(nativeExtensions, name) })
	}
	slices.Sort(names)
	if names = slices.Compact(names); len(names) > 0 {
		commands = append(commands, map[string]any{"image": imagePHPInstaller, "src": program, "dest": program},
			map[string]any{"cmd": order + strings.Join(names, " ")})
	}
	step["commands"] = commands
}

// composerList turns the list of installed packages into the one of Composer 1 for the old versions of
// Laravel that do not understand the one of Composer 2 and stop in every page.
const composerList = `<?php
$list = '/app/vendor/composer/installed.json';
$laravel = '/app/vendor/laravel/framework/src/Illuminate/Foundation/PackageManifest.php';
if (is_file($list) && is_file($laravel) && strpos(file_get_contents($laravel), "['packages']") === false) {
    $installed = json_decode(file_get_contents($list), true);
    if (isset($installed['packages'])) {
        file_put_contents($list, json_encode($installed['packages']));
    }
}
`

// finishApache leaves out the caches of Laravel (see startApache) and gives the files to the user of Apache, since
// these projects write in their own folders.
func finishApache(step map[string]any) {
	commands := slices.DeleteFunc(commandsOf(step), func(c any) bool {
		m, _ := c.(map[string]any)
		order, _ := m["cmd"].(string)
		return strings.HasPrefix(order, "php artisan ") && strings.HasSuffix(order, ":cache")
	})
	step["commands"] = append(commands, map[string]any{"cmd": "php " + composerListPath},
		map[string]any{"cmd": "chown -R www-data:www-data /app"})
}

func commandsOf(step map[string]any) []any {
	commands, _ := step["commands"].([]any)
	return commands
}

func fileCommand(name, path string) map[string]any { return map[string]any{"name": name, "path": path} }

// useImage changes the image from which a step copies a file.
func useImage(step map[string]any, from, to string) {
	for _, c := range commandsOf(step) {
		if m, _ := c.(map[string]any); m["image"] == from {
			m["image"] = to
		}
	}
}

// redirectPHP gives the proxy of the PHP components on Apache the address of the MySQL of the sandbox (CA-DAT-01.3). A
// project without framework that reads its address from the environment goes through the proxy too, since it may read
// there only the host and have the rest in its code.
func redirectPHP(rc recipe.Recipe, env map[string]map[string]string) {
	db, ok := serviceOf(rc, recipe.KindDatabase)
	if !ok || db.Engine != EngineMySQL {
		return
	}
	for _, c := range rc.Components {
		if c.BuildEnv[PHPApache] == "" {
			continue
		}
		vars := env[c.Name]
		vars[phpSQLEnv] = databaseURL(db)
		if c.Framework == "" {
			vars["DB_HOST"] = "127.0.0.1"
			setIfPresent(vars, "127.0.0.1", "MYSQL_HOST", "DATABASE_HOST", "DB_SERVER")
		}
	}
}
