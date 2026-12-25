package seed

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// CA-DAT-04.1: the code of a project says how it writes its roles.
func TestDAT04_1_RoleWordsOfTheCode(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(dir, "vendor"), 0o750))
	for name, code := range map[string]string{
		"a.js": "if (user.role === 'ADMIN') {}\nif (u.role !== 'ADMIN') {}\n" +
			"const x = {type: 'Submit'}",
		"b.php": `if ($_SESSION['user_type'] == "Editor") {}`, "vendor/c.php": "$role = 'Hidden';",
		"d.md": "role: 'x y'"} {
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(code), 0o600))
	}
	assert.Equal(t, []string{"ADMIN", "Editor"}, roleWords(dir))
}
