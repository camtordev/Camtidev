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
	assert.Contains(t, hash("views.py", "from django.contrib.auth.hashers import check_password\n"), "make_password")
	for name, code := range map[string]string{"views.py": "if u.password == password:",
		"a.js":  "if (user.password !== password) {",
		"l.php": "$q = \"SELECT * FROM users WHERE email='$e' AND password = '$password'\";"} {
		assert.Contains(t, hash(name, code), "$BUNJI_PASSWORD", name)
	}
	const plain = "@Query(\"from Registation where email=:username and password=:password\")"
	assert.Contains(t, hash("Repository.java", plain), "$BUNJI_PASSWORD")
	assert.Empty(t, hash("Repository.java", plain+"\nnew BCryptPasswordEncoder()"))
	assert.Equal(t, nodeHash, hash("options.ts", `import { compare } from "bcrypt";`))
	assert.Contains(t, hash("user.rb", "  devise :database_authenticatable, :recoverable\n"), "Devise::Encryptor")
	assert.Contains(t, hash("user.rb", "class User\n  has_secure_password\nend"), "BCrypt::Password")
	assert.Empty(t, hash("user.rb", "  devise :omniauthable\n"), "it keeps no password")
	assert.Empty(t, hash("forms.py", "if password == password2:"))
}

// CA-DAT-04.1: a project of Django with a model of users of its own signs in with it (The Story Vault).
func TestDAT04_1_OwnModelOfUsers(t *testing.T) {
	for code, want := range map[string]bool{
		"class User(models.Model):\n    name = models.CharField()\n\n    password = models.CharField()\n": true,
		"class User(AbstractUser):\n    password = models.CharField()\n":                                  false,
		"class Order(models.Model):\n    x = 1\nclass Y:\n    password = 1\n":                             false,
		"class Customer(models.Model):\n    name = 1\n\nclass Z(models.Model):\n    password = 1\n":       false,
	} {
		dir := t.TempDir()
		require.NoError(t, os.WriteFile(filepath.Join(dir, "models.py"), []byte(code), 0o600))
		assert.Equal(t, want, hasOwnUsers(dir), code)
	}
}
