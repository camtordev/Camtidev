package ingest

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// HU-ING-01: the copy gets each configuration that the project only has as an example, and nothing else: not one
// that is there, nor the ones of the tests, nor what is not a configuration.
func TestING01_ConfigurationsWithOnlyAnExample(t *testing.T) {
	dir := t.TempDir()
	write := func(name string) {
		p := filepath.Join(dir, filepath.FromSlash(name))
		require.NoError(t, os.MkdirAll(filepath.Dir(p), 0o750))
		require.NoError(t, os.WriteFile(p, []byte("of "+name), 0o600))
	}
	for _, name := range []string{"src/main/resources/application-example.properties.txt",
		"config/database.yml.example",
		"inc/config.sample.php", "inc/config.php", "app/local_settings.py.dist", "example.config.js",
		"tests/config.example.json", "views/user-template.php", "templates/email.html", "phpunit.xml.dist",
		".env.example",
		"node_modules/x/config.example.js", "keys.json"} {
		write(name)
	}

	made, err := completeConfigs(dir)

	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"src/main/resources/application.properties", "config/database.yml",
		"app/local_settings.py", "config.js"}, made)
	data, err := os.ReadFile(filepath.Join(dir, "config", "database.yml"))
	require.NoError(t, err)
	assert.Equal(t, "of config/database.yml.example", string(data))
	data, err = os.ReadFile(filepath.Join(dir, "inc", "config.php"))
	require.NoError(t, err)
	assert.Equal(t, "of inc/config.php", string(data))
	made, err = completeConfigs(dir)
	require.NoError(t, err)
	assert.Empty(t, made)
}
