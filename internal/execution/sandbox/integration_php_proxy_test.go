//go:build integration

package sandbox

import (
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// proxyClient connects as the code of these projects does, with the user and the names of another database.
const proxyClient = `$c = new PDO('mysql:host=localhost;dbname=shop', 'root', '');
$c->exec('CREATE DATABASE other'); $c->exec('CREATE TABLE shop.t (n varchar(20), k int NOT NULL)');
$c->exec("INSERT INTO ` + "`shop`.`t`" + ` (n) VALUES ('in shop.t')");
$c = new PDO('mysql:host=127.0.0.1;port=3307', 'x', 'y'); $c->exec('USE other');
echo $c->query('SELECT concat(database(), " ", n, " ", k) FROM other.t')->fetchColumn();
foreach (array('SHOW TABLES FROM other LIKE "t"', 'SHOW FULL COLUMNS FROM t FROM other', 'SELECT count(*) ' .
    'FROM information_schema.tables WHERE table_schema = "other" AND table_name = "t"') as $sql) {
    echo ' | ', $c->query($sql)->fetchColumn();
}`

// HU-DAT-01, CA-DAT-01.3: a PHP program that names a MySQL of its own computer works on the one of the sandbox,
// whatever user, password and database it gives, in the oldest and the newest PHP with an image.
func TestDAT01_3_ProxyOfMySQLForPHP(t *testing.T) {
	const name = "bunji-itest-phpproxy"
	docker := func(args ...string) string {
		out, _ := exec.Command("docker", args...).CombinedOutput()
		return string(out)
	}
	clean := func() { docker("rm", "-fv", name); docker("network", "rm", name) }
	clean()
	t.Cleanup(clean)
	docker("network", "create", name)
	args := []string{"run", "-d", "--name", name, "--network", name, "-e", "MYSQL_DATABASE=" + DBName, "-e",
		"MYSQL_USER=" + DBUser, "-e", "MYSQL_PASSWORD=" + DBPassword, "-e", "MYSQL_ROOT_PASSWORD=" + DBPassword,
		imageMySQL}
	docker(args...)
	mysql := func(sql string) string {
		return docker("exec", "-e", "MYSQL_PWD="+DBPassword, name, "mysql", "-h127.0.0.1", "-u"+DBUser, "-N", "-e",
			sql, DBName)
	}
	require.Eventually(t, func() bool { return mysql("SELECT 41+1") == "42\n" }, 2*time.Minute, time.Second)
	proxy, err := filepath.Abs("mysql-proxy.php")
	require.NoError(t, err)

	for _, version := range []string{"5.6", "8.4"} {
		out := docker("run", "--rm", "--network", name, "-v", proxy+":/proxy.php:ro", "-e", "CLIENT="+proxyClient, "-e",
			phpSQLEnv+"=mysql://"+DBUser+":"+DBPassword+"@"+name+":3306/"+DBName, phpApacheImages[version], "sh", "-c",
			`docker-php-ext-install pdo_mysql >/dev/null 2>&1; php /proxy.php & `+
				`while [ ! -S /tmp/mysql.sock ]; do sleep 0.1; done; php -r "$CLIENT"`)
		assert.Contains(t, out, "app in shop.t 0 | t | n | 1", version)
		mysql("DROP TABLE t")
	}
}
