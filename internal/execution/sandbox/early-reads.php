<?php
// Loaded by PHP before artisan. Many applications of Laravel read a table while they start, to share its data with all
// their pages. In an empty database that stops every order of artisan, also the one that creates the tables. Here a
// read of a table that is not there yet finds nothing, as in a table without rows. The orders that load data are left
// as they are, and so are the pages.
(static function (): void {
    $args = $_SERVER['argv'] ?? [];
    $load = getcwd() . '/vendor/autoload.php';
    if (PHP_SAPI !== 'cli' || basename($args[0] ?? '') !== 'artisan' || strpos($args[1] ?? '', 'db:') === 0
        || !is_file($load)) {
        return;
    }
    require_once $load;
    $base = 'Illuminate\Database\Connection';
    if (!class_exists($base) || !method_exists($base, 'resolverFor')) {
        return;
    }
    $kinds = ['mysql' => 'MySqlConnection', 'mariadb' => 'MariaDbConnection', 'pgsql' => 'PostgresConnection',
        'sqlite' => 'SQLiteConnection'];
    foreach ($kinds as $driver => $class) {
        if (!class_exists("Illuminate\\Database\\$class")) {
            continue;
        }
        eval("namespace Bunji; class Early$class extends \\Illuminate\\Database\\$class {
            protected function run(\$query, \$bindings, \\Closure \$callback) {
                try {
                    return parent::run(\$query, \$bindings, \$callback);
                } catch (\\Illuminate\\Database\\QueryException \$e) {
                    if (preg_match('/^\\s*select\\b/i', \$query)
                        && preg_match('/42S02|42P01|no such table/', (string) \$e->getMessage())) {
                        return [];
                    }
                    throw \$e;
                }
            }
        }");
        $early = "Bunji\\Early$class";
        $base::resolverFor($driver, static function ($pdo, $database, $prefix, $config) use ($early) {
            return new $early($pdo, $database, $prefix, $config);
        });
    }
})();
