package seed

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

// CA-DAT-04.1: the test user of a Laravel app gets its name in the columns the users table has. pingcrm has
// first_name and last_name and no name column, and writing name failed the seed stage.
func TestDAT04_1_LaravelUserWritesOnlyTheColumnsTheTableHas(t *testing.T) {
	for _, col := range []string{"name", "first_name", "last_name", "role"} {
		assert.Contains(t, laravelUser, "if ($has('"+col+"'))", col)
	}
	assert.NotContains(t, laravelUser, "forceFill(['name' => getenv('BUNJI_NAME'),",
		"name is never written without checking the column")
	assert.True(t, strings.HasSuffix(laravelUser, "echo 'bunji-user-ok';"))
}

// CA-DAT-04.1: a login that is not an address is the username of the users table (inventory-management-system).
func TestDAT04_1_LaravelUserWithUsername(t *testing.T) {
	assert.Contains(t, laravelUser, "firstOrNew([$key => $login])")
	assert.Contains(t, laravelUser, "$has('username') && ! str_contains($login, '@') ? 'username' : 'email'")
}

// CA-DAT-04.1: the password is checked after it is written, since the model may hash it once more
// (wareshouse-management-system).
func TestDAT04_1_LaravelUserIsLeftWithAPasswordThatWorks(t *testing.T) {
	saved := strings.Index(laravelUser, "$u->save();")
	checked := strings.Index(laravelUser, "Hash::check($p")
	assert.Greater(t, checked, saved)
	assert.Contains(t, laravelUser, "if (! $ok()) { $u->forceFill(['password' => $p]); $u->save(); }")
}
