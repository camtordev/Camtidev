package seed

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// CA-DAT-04.1: the password of a test user is hashed as the code of the project does, with its own library.
func TestDAT04_1_HashOfTheProject(t *testing.T) {
	hash := func(name, code string) string {
		dir := t.TempDir()
		require.NoError(t, os.WriteFile(filepath.Join(dir, "x.md"), []byte("md5($pass)"), 0o600))
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(code), 0o600))
		command := hasherOf(dir)
		if command == nil {
			return ""
		}
		return command[len(command)-1]
	}
	assert.Equal(t, nodeHash, hash("user.js", "const bcrypt = require('bcryptjs');"))
	assert.Contains(t, hash("login.php", "$x = md5($file); if (password_verify($p, $h)) {}"), "PASSWORD_BCRYPT")
	assert.Contains(t, hash("login.php", "$q = md5($_POST['password']);"), "md5($p)")
	assert.Contains(t, hash("login.php", "$q = sha1($password);"), "sha1($p)")
	assert.Equal(t, werkzeugHash, hash("a.py", "from werkzeug.security import check_password_hash\n"))
	assert.Empty(t, hash("login.php", "$x = md5($file);"))
}
