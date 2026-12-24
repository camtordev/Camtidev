package sandbox

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// HU-EJE-02: choosing the version of PHP changes its image and does not compile PHP again; any other plan is
// untouched.
func TestEJE02_PHPComesFromItsImage(t *testing.T) {
	const before = `{"mise":"[tools]\n  node = \"24.24.0\"\n  php = \"8.4.29\"\n\n[settings]",` +
		`"image":"frankenphp:php8.4.29"}`
	plan := filepath.Join(t.TempDir(), "plan.json")
	read := func(env map[string]string) string {
		require.NoError(t, os.WriteFile(plan, []byte(before), 0o600))
		require.NoError(t, adaptPHP(plan, t.TempDir(), env))
		data, err := os.ReadFile(plan)
		require.NoError(t, err)
		return string(data)
	}

	assert.JSONEq(t, `{"mise":"[tools]\n  node = \"24.24.0\"\n\n[settings]","image":"frankenphp:php8.4.29"}`,
		read(map[string]string{"RAILPACK_PACKAGES": "php@8.4"}))
	assert.Equal(t, before, read(nil))
}

// HU-EJE-02: the packages of a project older than every image are resolved again.
func TestEJE02_ComposerUpdate(t *testing.T) {
	plan := filepath.Join(t.TempDir(), "plan.json")
	require.NoError(t, os.WriteFile(plan, []byte(`{"cmd":"composer install --no-scripts"}`), 0o600))

	require.NoError(t, adaptPHP(plan, t.TempDir(), map[string]string{ComposerUpdate: "1"}))

	data, err := os.ReadFile(plan)
	require.NoError(t, err)
	assert.JSONEq(t, `{"cmd":"env COMPOSER_NO_SECURITY_BLOCKING=1 composer update --no-scripts"}`, string(data))
}

// HU-EJE-02: a project without Node has no tool left when PHP comes from its image, and the folders that the plan
// copies must exist (F-LAR).
func TestEJE02_PHPWithoutOtherTools(t *testing.T) {
	plan := filepath.Join(t.TempDir(), "plan.json")
	const before = `{"cmd":"mise install","mise":"[tools]\n  php = \"8.4.29\"\n"}`
	require.NoError(t, os.WriteFile(plan, []byte(before), 0o600))

	require.NoError(t, adaptPHP(plan, t.TempDir(), map[string]string{"RAILPACK_PACKAGES": "php@8.4"}))

	data, err := os.ReadFile(plan)
	require.NoError(t, err)
	assert.Contains(t, string(data), "mkdir -p /mise/shims /mise/installs")
	assert.NotContains(t, string(data), "php =")
}

// HU-EJE-02: Composer sees the whole project when its composer.json has patches or packages in folders (urlhub).
func TestEJE02_ComposerWithFilesOfTheProject(t *testing.T) {
	const before = `{"commands":[{"dest":"composer.json","src":"composer.json"},{"cmd":"composer install "}]}`
	const whole = `{"commands":[{"dest":".","src":"."},{"cmd":"composer install "}]}`
	for manifest, want := range map[string]string{
		`{"require":{"cweagans/composer-patches":"^2.0"}}`:         whole,
		`{"repositories":[{"type": "path","url":"./packages/*"}]}`: whole,
		`{"require":{"laravel/framework":"^12"}}`:                  before,
	} {
		dir := t.TempDir()
		plan := filepath.Join(dir, "plan.json")
		require.NoError(t, os.WriteFile(plan, []byte(before), 0o600))
		require.NoError(t, os.WriteFile(filepath.Join(dir, "composer.json"), []byte(manifest), 0o600))

		require.NoError(t, adaptPHP(plan, dir, nil))

		data, err := os.ReadFile(plan)
		require.NoError(t, err)
		assert.JSONEq(t, want, string(data), manifest)
	}
}
