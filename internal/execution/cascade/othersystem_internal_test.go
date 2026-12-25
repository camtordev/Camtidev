package cascade

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

// HU-EJE-02: the packages of another system do not stop the installation of a project written there: they are left out
// of whatever command installs its list, and the rest of it stays (mini-digi).
func TestEJE02_RequirementsOfAnotherSystem(t *testing.T) {
	const list = "Django==6.1\npywin32==312\npypiwin32==223\r\nPyWinPTY\nappnope==0.1 ; sys_platform == 'darwin'\n" +
		"pywin32-tools-like==1\nwmi-fork==2\nredis==8.1\n"
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "requirements.txt"), []byte(list), 0o600))
	component := func(command string) recipe.Recipe {
		c := recipe.Component{Name: "app", Path: ".", Language: "python"}
		if command != "" {
			c.BuildEnv = map[string]string{railpackInstallCmd: command}
		}
		return recipe.Recipe{Components: []recipe.Component{c}}
	}

	rc := component("")
	withoutForeign(&rc, dir)
	command := rc.Components[0].BuildEnv[railpackInstallCmd]
	assert.Contains(t, command, "pip install -r "+linuxRequirements)
	assert.NotRegexp(t, "[\"'()$*;]", command, "Railpack loses the quotes")
	filter, _, _ := strings.Cut(command, " && ")
	sh := exec.CommandContext(t.Context(), "sh", "-c", strings.Replace(filter, "| sh", "| sed s,/tmp/,, | sh", 1))
	sh.Dir = dir
	require.NoError(t, sh.Run())
	out, err := os.ReadFile(filepath.Join(dir, filepath.Base(linuxRequirements)))
	require.NoError(t, err)
	assert.Equal(t, "Django==6.1\npywin32-tools-like==1\nwmi-fork==2\nredis==8.1\n", string(out))

	rc = component("prepare && uv pip install -r requirements.txt")
	withoutForeign(&rc, dir)
	once := rc.Components[0].BuildEnv[railpackInstallCmd]
	assert.Contains(t, once, "&& prepare && uv pip install -r "+linuxRequirements)
	withoutForeign(&rc, dir)
	assert.Equal(t, once, rc.Components[0].BuildEnv[railpackInstallCmd])

	require.NoError(t, os.WriteFile(filepath.Join(dir, "requirements.txt"), []byte("Django==6.1\n"), 0o600))
	rc = component("")
	withoutForeign(&rc, dir)
	assert.Empty(t, rc.Components[0].BuildEnv)
}

// HU-EJE-02: npm is told to go on when a package of the project is for another system, once.
func TestEJE02_NodePackageOfAnotherSystem(t *testing.T) {
	c := recipe.Component{Name: "app", Language: "javascript"}
	f := &sandbox.Failure{Stage: sandbox.StageBuild, Component: "app",
		Log: "npm error code EBADPLATFORM\nnpm error notsup Unsupported platform for rollup-win32-x64-msvc@4.1.0"}
	assert.NotEmpty(t, fixNode(&c, t.TempDir(), nodePackage{}, f))
	assert.Equal(t, "true", c.BuildEnv[npmForce])
	assert.Empty(t, fixNode(&c, t.TempDir(), nodePackage{}, f))
}
