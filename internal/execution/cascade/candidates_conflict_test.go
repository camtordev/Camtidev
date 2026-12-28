package cascade_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/execution/cascade"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

// HU-EJE-03: the library of the project that does not find a name in another one is updated, whichever they are; a
// name that the project itself does not find is a failure of its code.
func TestEJE03_LibrariesThatDoNotGoTogether(t *testing.T) {
	const site = `  File "/app/.venv/lib/python3.11/site-packages/`
	log := `  File "/app/app/__init__.py", line 3, in <module>` + "\n" +
		site + `some_login/__init__.py", line 12` + "\n" +
		site + `some_login/utils.py", line 14` +
		"\nImportError: cannot import name 'x' from 'toolz.urls'\n"
	files := map[string]string{"requirements.txt": "Toolz==3.0\nSome-Login==0.6.2\n"}
	guide := cascade.NewGuide(nil, nil, nil)

	next, ok, _ := guided{"python", files, nil, sandbox.StageStart, log}.next(t, guide)

	require.True(t, ok)
	assert.Equal(t, []string{"update:Some-Login"}, guide.Entries()[0].Offered)
	assert.Contains(t, next.Components[0].BuildEnv["RAILPACK_INSTALL_CMD"], "pip install --upgrade Some-Login")

	_, ok, _ = guided{"python", files, nil, sandbox.StageStart, `  File "/app/app/__init__.py", line 3` +
		"\nImportError: cannot import name 'x' from 'app.models'\n"}.next(t, cascade.NewGuide(nil, nil, nil))
	assert.False(t, ok)
}
