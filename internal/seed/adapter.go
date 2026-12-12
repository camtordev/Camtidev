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
}

// laravelUser creates the user with Eloquent and the Hash facade, so the password gets the hash of
// the application; the role goes to a role column when the users table has one.
const laravelUser = `$u = \App\Models\User::query()->firstOrNew(['email' => getenv('BUNJI_LOGIN')]);` +
	`$u->forceFill(['name' => getenv('BUNJI_NAME'),` +
	` 'password' => \Illuminate\Support\Facades\Hash::make(getenv('BUNJI_PASSWORD'))]);` +
	`if (\Illuminate\Support\Facades\Schema::hasColumn($u->getTable(), 'role')) {` +
	` $u->forceFill(['role' => getenv('BUNJI_ROLE')]); }` +
	`$u->save(); echo 'bunji-user-ok';`

// adapters by framework.
var adapters = map[string]adapter{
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
