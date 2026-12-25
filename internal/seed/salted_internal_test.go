package seed

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// CA-DAT-04.1: a hash of the password with something else is not the plain one: a user written so could not sign in.
func TestDAT04_1_SaltedHash(t *testing.T) {
	for _, code := range []string{"md5($password . $salt)", "sha1($_POST['password'] . SALT)", "md5($pass.'x')"} {
		dir := t.TempDir()
		require.NoError(t, os.WriteFile(filepath.Join(dir, "a.php"), []byte("<?php $h = "+code+";"), 0o600))
		assert.Empty(t, hasherOf(dir), code)
	}
}
