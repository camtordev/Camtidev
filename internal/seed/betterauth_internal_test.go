package seed

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// CA-DAT-04.1 (E-109): a project of better-auth hashes the password with better-auth itself, before bcrypt or Argon2
// that it may also use for other things.
func TestDAT04_1_HashOfBetterAuth(t *testing.T) {
	for name, code := range map[string]string{
		"auth.ts":      "import { betterAuth } from \"better-auth\";\nimport bcrypt from 'bcrypt';\n",
		"client.js":    "const { createAuthClient } = require('better-auth/react');\n",
		"package.json": `{"dependencies": {"better-auth": "^1.2.7", "bcrypt": "^5.1.1"}}`,
	} {
		dir := t.TempDir()
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(code), 0o600))
		assert.Equal(t, []string{"node", "-e", betterAuthHash}, hasherOf(dir), name)
	}
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "a.ts"), []byte("import x from 'better-authority';"), 0o600))
	assert.Nil(t, hasherOf(dir))
}
