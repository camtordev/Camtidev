package stack

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/analysis"
)

// HU-ANA-01: Rails with Vite is Rails, and the comment after a value of the example does not hide the database.
func TestANA01_RailsWithViteAndCommentedDatabase(t *testing.T) {
	dir := t.TempDir()
	for name, text := range map[string]string{
		"Gemfile":        "gem 'rails', '~> 7.0'\n",
		"package.json":   `{"dependencies":{"vue":"3"},"devDependencies":{"vite":"4"}}`,
		".env.example":   "DB_CONNECTION=pgsql # e.g. mysql, pgsql\n",
		"tsconfig.json":  "{}",
		"config/app.txt": "",
	} {
		p := filepath.Join(dir, name)
		require.NoError(t, os.MkdirAll(filepath.Dir(p), 0o750))
		require.NoError(t, os.WriteFile(p, []byte(text), 0o600))
	}
	d, err := NewEmbedded()
	require.NoError(t, err)
	rep, err := d.DetectStack(t.Context(), dir)
	require.NoError(t, err)
	require.Len(t, rep.Components, 1)
	assert.Equal(t, "rails", rep.Components[0].Framework)
	assert.Equal(t, "ruby", rep.Components[0].Language)
	require.Len(t, rep.Databases, 1)
	assert.Equal(t, "postgresql", rep.Databases[0].Engine)

	assert.True(t, analysis.IsEnvExample("ENV_FORMAT.json"))
	assert.False(t, analysis.IsEnvExample(".env.sample.local"), "D-20")
	assert.False(t, analysis.IsEnvExample("environment.js"))
}
