package cascade

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

// HU-EJE-02: the photo of an installation that contradicts itself is installed as it is, once (mini-digi); a list that
// leaves something to pip is not one.
func TestEJE02_ListOfPackagesThatContradictsItself(t *testing.T) {
	photo := strings.Repeat("a-b[c]==1.2.0\nd==3 ; python_version > '3'\n", 5)
	install := func(list, command, log string) (string, bool) {
		dir := t.TempDir()
		require.NoError(t, os.WriteFile(filepath.Join(dir, requirementsFile), []byte(list), 0o600))
		rc := recipe.Recipe{Components: []recipe.Component{{Name: "app", Language: "python"}}}
		if command != "" {
			setInstall(&rc.Components[0], command)
		}
		f := &sandbox.Failure{Stage: sandbox.StageBuild, Component: "app", Log: log}
		done := Cascade{}.asFrozen(context.Background(), dir, &rc, f)
		return rc.Components[0].BuildEnv[railpackInstallCmd], done
	}
	const refused = "ERROR: ResolutionImpossible: for help visit https://pip.pypa.io"

	command, done := install(photo, "", refused)
	assert.True(t, done)
	assert.Contains(t, command, "pip install --no-deps -r requirements.txt")
	command, _ = install(photo, "x && pip install -r "+linuxRequirements, refused)
	assert.Equal(t, "x && pip install --no-deps -r "+linuxRequirements, command)
	_, done = install(photo, command, refused)
	assert.False(t, done, "once")
	_, done = install(photo+"flask>=2\n", "", refused)
	assert.False(t, done)
	_, done = install("a==1\n", "", refused)
	assert.False(t, done, "too few")
	_, done = install(photo, "", "error: gcc failed")
	assert.False(t, done)
}
