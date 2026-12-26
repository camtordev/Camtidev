package workbench_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/workbench"
)

func project(t *testing.T) *workbench.Project {
	t.Helper()
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(filepath.Dir(dir), "outside.txt"), []byte("outside"), 0o600))
	for name, text := range map[string]string{
		"app/user.py": "import os\n\nKEY = os.environ['APP_KEY']\n", ".env": "SECRET=real\n",
		"node_modules/x/a.js": "APP_KEY", "config/db.yml": "password: hunter2secret\nhost: db\n",
	} {
		p := filepath.Join(dir, filepath.FromSlash(name))
		require.NoError(t, os.MkdirAll(filepath.Dir(p), 0o750))
		require.NoError(t, os.WriteFile(p, []byte(text), 0o600))
	}
	return workbench.New(dir)
}

// CA-EJE-03.1 (D-25): the model reads, lists and searches the project to find the cause of a failure.
func TestEJE03_1_LookAtTheProject(t *testing.T) {
	p := project(t)

	text, err := p.Show(workbench.Look{Read: "/app/user.py", From: 3})
	require.NoError(t, err)
	assert.True(t, strings.HasPrefix(text, "3: KEY = "), text)
	text, err = p.Show(workbench.Look{List: "."})
	require.NoError(t, err)
	assert.Contains(t, text, "app/\n")
	text, err = p.Show(workbench.Look{Search: `environ\[`})
	require.NoError(t, err)
	assert.Contains(t, text, "app/user.py:3:")
	text, err = p.Show(workbench.Look{Search: `nothing here`})
	require.NoError(t, err)
	assert.Equal(t, "no matches", text)
	assert.Equal(t, []string{"APP_KEY"}, p.EnvNames())
}

// The model never sees what is outside the copy of the project, nor its real secrets.
func TestEJE03_1_LookOnlyAtTheProject(t *testing.T) {
	p := project(t)

	for _, l := range []workbench.Look{{Read: "../outside.txt"}, {Read: "/etc/passwd"}, {Read: ".env"}, {List: ".."},
		{Search: "("}, {}} {
		_, err := p.Show(l)
		assert.ErrorIs(t, err, workbench.ErrLook, "%+v", l)
	}
	text, err := p.Show(workbench.Look{Read: "config/db.yml"})
	require.NoError(t, err)
	assert.NotContains(t, text, "hunter2secret")
}

// E-83: the cause of a failure is often at the beginning of its log, before a long stack of calls.
func TestEJE03_1_DigestOfALog(t *testing.T) {
	var log strings.Builder
	log.WriteString("Booting\napp-1 | KeyError: 'APP_KEY' is missing\n")
	for i := range 300 {
		fmt.Fprintf(&log, "  from /gems/lib/%d.rb in call\n", i)
		fmt.Fprintf(&log, "7f0a1b2c3000-7f0a1b2c4000 r-xp 00000000 fd:00 %d /usr/lib/x.so\n", i)
	}
	log.WriteString("exit 1\n")

	text := workbench.Digest(log.String())

	assert.Contains(t, text, "KeyError: 'APP_KEY'")
	assert.Contains(t, text, "exit 1")
	assert.NotContains(t, text, "r-xp")
	assert.Less(t, strings.Count(text, "\n"), 80)
	assert.Equal(t, "short\nlog", workbench.Digest("short\nlog\n"))
}

// E-85: the code that hashes a password is not a secret, and the model has to read it; a literal still is.
func TestEJE03_1_CodeIsNotHidden(t *testing.T) {
	dir := t.TempDir()
	code := "password_hash = hash(raw)\npassword = 'x9'\n"
	require.NoError(t, os.WriteFile(filepath.Join(dir, "m.py"), []byte(code), 0o600))

	text, err := workbench.New(dir).Show(workbench.Look{Read: "m.py"})

	require.NoError(t, err)
	assert.Contains(t, text, "password_hash = hash(raw)")
	assert.NotContains(t, text, "x9")
}
