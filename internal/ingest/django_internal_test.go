package ingest

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// CA-ING-01.1: a Django project published without its manage.py gets the one that Django writes, with the settings that
// its own entry names (ECommerceShopingWebsite). One that has it stays as it is.
func TestING01_1_DjangoWithoutManage(t *testing.T) {
	dir := t.TempDir()
	write := func(name, text string) {
		p := filepath.Join(dir, filepath.FromSlash(name))
		require.NoError(t, os.MkdirAll(filepath.Dir(p), 0o750))
		require.NoError(t, os.WriteFile(p, []byte(text), 0o600))
	}
	write("web/shop/wsgi.py", "os.environ.setdefault('DJANGO_SETTINGS_MODULE', 'shop.settings')\n")
	write("web/shop/settings.py", "DEBUG = True\n")

	made, err := completeDjango(dir)

	require.NoError(t, err)
	assert.Equal(t, "web/manage.py", made)
	code, err := os.ReadFile(filepath.Join(dir, "web", "manage.py"))
	require.NoError(t, err)
	assert.Contains(t, string(code), "'DJANGO_SETTINGS_MODULE', 'shop.settings'")

	made, err = completeDjango(dir)
	require.NoError(t, err)
	assert.Empty(t, made)
}
