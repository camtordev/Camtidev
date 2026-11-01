package seed

import (
	"os"
	"path/filepath"
)

// adapter is what the seed stage knows about a framework.
type adapter struct {
	// commands returns the detected seed commands of the project at src.
	commands func(src string) []string
	// userCommand creates or updates one user; the values arrive as CAMTIDEV_* variables.
	userCommand []string
}

// laravelUser creates the user with Eloquent and the Hash facade, so the password gets the hash of
// the application; the role goes to a role column when the users table has one.
const laravelUser = `$u = \App\Models\User::query()->firstOrNew(['email' => getenv('CAMTIDEV_LOGIN')]);` +
	`$u->forceFill(['name' => getenv('CAMTIDEV_NAME'),` +
	` 'password' => \Illuminate\Support\Facades\Hash::make(getenv('CAMTIDEV_PASSWORD'))]);` +
	`if (\Illuminate\Support\Facades\Schema::hasColumn($u->getTable(), 'role')) {` +
	` $u->forceFill(['role' => getenv('CAMTIDEV_ROLE')]); }` +
	`$u->save(); echo 'camtidev-user-ok';`

// adapters by framework.
var adapters = map[string]adapter{
	"laravel": {
		commands: func(src string) []string {
			cmds := []string{"php artisan migrate --force"}
			if exists(filepath.Join(src, "database", "seeders", "DatabaseSeeder.php")) {
				cmds = append(cmds, "php artisan db:seed --force")
			}
			return cmds
		},
		userCommand: []string{"php", "artisan", "tinker", "--execute=" + laravelUser},
	},
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
