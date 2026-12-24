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
	// optionalUser makes a failure of userCommand a warning: the user model of the project may ask for more data.
	optionalUser bool
}

// laravelUser creates the user with Eloquent and the Hash facade, so the password gets the hash of
// the application. The name goes to the name columns the users table has: name, or first_name and last_name
// (pingcrm has no name column, and writing one failed the seed); the role goes to a role column when there is one. A
// login that is not an address is the username of a table with that column, which needs an address as well.
const laravelUser = `$login = getenv('BUNJI_LOGIN'); $t = (new \App\Models\User)->getTable();` +
	`$has = fn ($c) => \Illuminate\Support\Facades\Schema::hasColumn($t, $c);` +
	`$key = $has('username') && ! str_contains($login, '@') ? 'username' : 'email';` +
	`$u = \App\Models\User::query()->firstOrNew([$key => $login]);` +
	`if (! $u->exists && $key === 'username' && $has('email')) {` +
	` $u->forceFill(['email' => $login.'@example.com']); }` +
	`if (! $u->exists && $key === 'email' && $has('username')) {` +
	` $u->forceFill(['username' => getenv('BUNJI_NAME')]); }` +
	`$u->forceFill(['password' => \Illuminate\Support\Facades\Hash::make(getenv('BUNJI_PASSWORD'))]);` +
	`if ($has('name')) { $u->forceFill(['name' => getenv('BUNJI_NAME')]); }` +
	`if ($has('first_name')) { $u->forceFill(['first_name' => getenv('BUNJI_NAME')]); }` +
	`if ($has('last_name')) { $u->forceFill(['last_name' => 'Bunji']); }` +
	`if ($has('role')) { $u->forceFill(['role' => getenv('BUNJI_ROLE')]); }` +
	`$u->save(); echo 'bunji-user-ok';`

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
			if exists(filepath.Join(src, "database", "seeders", "DatabaseSeeder.php")) {
				return []string{"php artisan db:seed --force"}
			}
			return nil
		},
		userCommand: []string{"php", "artisan", "tinker", "--execute=" + laravelUser},
	},
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
