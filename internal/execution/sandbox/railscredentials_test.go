package sandbox

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEJE02_SecretsThatRailsCannotDoWithout(t *testing.T) {
	assert.Equal(t, [][]string{{"database", "username"}, {"aws", "key"}, {"token"}}, secretsOf(
		"a = Rails.application.credentials.database[:username]\n"+
			"b = Rails.application.credentials.aws.key.present?\n"+
			"c = Rails.application.credentials.token!\n"+
			"# d = Rails.application.credentials.old[:name]\n"+
			"e = Rails.application.credentials.dig(:aws, :other)\n"+
			"f = Rails.application.credentials.stripe&.fetch(:key)\n"+
			"g = Rails.application.credentials.alone\n"))
}

func TestEJE02_RailsWithSecretsOfTheSandbox(t *testing.T) {
	src := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(src, "config"), 0o750))
	file := filepath.Join(src, "config", "credentials.yml.enc")
	code := filepath.Join(src, "config", "database.yml")
	require.NoError(t, os.WriteFile(code, []byte("user: <%= Rails.application.credentials.db[:user] %>\n"), 0o600))
	none, err := RailsSecrets(src, ".")
	require.NoError(t, err)
	assert.Empty(t, none, "the project has no secrets")

	require.NoError(t, os.WriteFile(file, []byte("of the author"), 0o600))
	secrets, err := RailsSecrets(src, ".")
	require.NoError(t, err)
	require.Equal(t, [][]string{{"db", "user"}}, secrets)
	restore, err := WriteRailsSecrets(src, ".", func(string) string { return "x" },
		strings.NewReader(strings.Repeat("n", 12)))
	require.NoError(t, err)
	data, err := os.ReadFile(file)
	require.NoError(t, err)
	assert.Len(t, strings.Split(string(data), "--"), 3)
	require.NoError(t, restore())
	data, err = os.ReadFile(file)
	require.NoError(t, err)
	assert.Equal(t, "of the author", string(data), "the later stages need the copy as it was")

	assert.Equal(t, "\x04\bI\"\babc\x06:\x06ET", string(marshalRuby([]byte("abc"))))
	assert.Equal(t, "\x04\bI\"\x02\x2c\x01", string(marshalRuby(make([]byte, 300))[:7]))
}
