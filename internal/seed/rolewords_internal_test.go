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

// CA-DAT-03.1: the table of the roles only takes the roles of the users: neither the parts of a page nor the types of
// other things.
func TestDAT03_1_RoleNamesOfTheCode(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "a.php"), []byte(`<a role="button"><div role="alert">`+
		`<?php if ($user['role'] == 'editor' || $type == 'invoice' || $u->user_type === "seller") {} ?>`), 0o600))
	assert.Equal(t, []string{"editor", "seller"}, roleNames(dir))
	assert.Empty(t, userModel(dir))
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "app", "Models"), 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "app", "Models", "User.php"), nil, 0o600))
	assert.Equal(t, `App\Models\User`, userModel(dir))
}
