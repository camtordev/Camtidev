package seed

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// CA-DAT-04.1: a Spring application gives the hash of a password with the library that its own file has inside
// (AmmaPickles-Ecommerce); an encoder with parameters of its own gives none.
func TestDAT04_1_HashOfSpring(t *testing.T) {
	for code, want := range map[string]string{
		"return new BCryptPasswordEncoder();":                                "bunji-hash \" + new",
		"return PasswordEncoderFactories.createDelegatingPasswordEncoder();": "bunji-hash {bcrypt}\" + new",
		"return new Argon2PasswordEncoder(16, 32, 1, 1 << 12, 3);":           "",
	} {
		dir := t.TempDir()
		require.NoError(t, os.WriteFile(filepath.Join(dir, "Security.java"), []byte(code), 0o600))
		command := springHasher(dir)
		if want == "" {
			assert.Nil(t, command, code)
			continue
		}
		require.Len(t, command, 4)
		assert.Contains(t, command[3], want)
	}
}
