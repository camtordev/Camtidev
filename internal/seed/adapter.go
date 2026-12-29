package seed

import (
	"os"
	"path/filepath"
)

// adapter is what the seed stage knows about a framework.
type adapter struct {
	// commands returns the detected seed commands of the project at src.
	commands func(src string) []string
	// migrate runs the migrations of the framework on the sandbox database; empty when the framework applies them
	// when it starts (Spring with Flyway or JPA).
	migrate string
	// migrationName finds, in the output of a failed migrate, the migration that was running.
	migrationName func(out string) string
	// userCommand creates or updates one user; the values arrive as BUNJI_* variables.
	userCommand []string
	// withoutTinker does the same when the tool of userCommand does not know how to run it, or is not installed.
	withoutTinker []string
	// optionalUser makes a failure of userCommand a warning: the user model of the project may ask for more data.
	optionalUser bool
}

// laravelUser creates the user with Eloquent and the Hash facade, so the password gets the hash of
// the application. The name goes to the name columns the users table has: name, or first_name and last_name
// (pingcrm has no name column, and writing one failed the seed); the role goes to a role column when there is one. A
// login that is not an address is the username of a table with that column, which needs an address as well.
//
// The model is the one of the configuration, since it is App\User before Laravel 8 and any project may move it. It is
// written for PHP 7.1, the oldest one of a Laravel that the sandbox runs.
const laravelUser = `if (! function_exists('str_contains')) {` +
	` function str_contains($text, $part) { return strpos($text, $part) !== false; } }` +
	`$login = getenv('BUNJI_LOGIN'); $m = config('auth.providers.users.model');` +
	`if (! $m || ! class_exists($m)) { $m = class_exists('App\Models\User') ? 'App\Models\User' : 'App\User'; }` +
	`$t = (new $m)->getTable();` +
	`$has = function ($c) use ($t) { return \Illuminate\Support\Facades\Schema::hasColumn($t, $c); };` +
	`$key = $has('username') && ! str_contains($login, '@') ? 'username' : 'email';` +
	`$u = $m::query()->firstOrNew([$key => $login]);` +
	`if (! $u->exists && $key === 'username' && $has('email')) {` +
	` $u->forceFill(['email' => $login.'@example.com']); }` +
	`if (! $u->exists && $key === 'email' && $has('username')) {` +
	` $u->forceFill(['username' => getenv('BUNJI_NAME')]); }` +
	`$u->forceFill(['password' => \Illuminate\Support\Facades\Hash::make(getenv('BUNJI_PASSWORD'))]);` +
	`if ($has('name')) { $u->forceFill(['name' => getenv('BUNJI_NAME')]); }` +
	`if ($has('first_name')) { $u->forceFill(['first_name' => getenv('BUNJI_NAME')]); }` +
	`if ($has('last_name')) { $u->forceFill(['last_name' => 'Bunji']); }` +
	`if ($has('role')) { $u->forceFill(['role' => getenv('BUNJI_ROLE')]); }` +
	`$u->save();` +
	// A model that hashes the password by itself has hashed the hash: it gets the plain one, and the table the right
	// one when that is not enough either (wareshouse-management-system).
	`$p = getenv('BUNJI_PASSWORD'); $ok = function () use ($m, $u, $p) { try {` +
	` return \Illuminate\Support\Facades\Hash::check($p, $m::query()->find($u->getKey())->getAuthPassword());` +
	` } catch (\Throwable $e) { return true; } };` +
	`if (! $ok()) { $u->forceFill(['password' => $p]); $u->save(); }` +
	`if (! $ok()) { \Illuminate\Support\Facades\DB::table($t)->where($u->getKeyName(), $u->getKey())` +
	`->update(['password' => \Illuminate\Support\Facades\Hash::make($p)]); }` +
	`echo 'bunji-user-ok';`

// laravelBoot starts the application for a text that follows, in the projects whose Tinker cannot run one given as an
// option, as the first versions.
const laravelBoot = `require 'vendor/autoload.php'; $app = require 'bootstrap/app.php';` +
	`$app->make(\Illuminate\Contracts\Console\Kernel::class)->bootstrap();`

// adapters by framework.
var adapters = map[string]adapter{
	"django": {
		commands:     func(string) []string { return nil },
		userCommand:  []string{"sh", "-c", djangoUser},
		optionalUser: true,
	},
	"laravel": {
		migrate:       "php artisan migrate --force",
		migrationName: laravelMigration,
		commands: func(src string) []string {
			// Laravel before 8, and the projects that come from it, keep them in seeds.
			for _, folder := range []string{"seeders", "seeds"} {
				if exists(filepath.Join(src, "database", folder, "DatabaseSeeder.php")) {
					return []string{"php artisan db:seed --force"}
				}
			}
			return nil
		},
		userCommand:   []string{"php", "artisan", "tinker", "--execute=" + laravelUser},
		withoutTinker: []string{"php", "-r", laravelBoot + laravelUser},
	},
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
