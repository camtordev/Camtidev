package sandbox

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/execution/recipe"
)

// CA-EJE-06.2: a server of Python or Node written to listen only for its own machine listens for the others too, on
// the same port, with nothing of the project changed; the other components load nothing.
func TestEJE06_2_ServersListenForAll(t *testing.T) {
	dir := t.TempDir()
	rc := recipe.Recipe{Components: []recipe.Component{{Name: "py", Language: "python"},
		{Name: "js", Language: "javascript"}, {Name: "other", Language: "javascript"}}}
	env := map[string]map[string]string{"py": {ListenEnv: "1"}, "js": {ListenEnv: "1"}, "other": {}}
	require.NoError(t, listenForAll(rc, dir, env))
	assert.Empty(t, env["other"])
	assert.Equal(t, []string{"./sql_redirect.py:/etc/bunji/python/sitecustomize.py:ro"}, sqlVolumes(env["py"]))
	assert.Equal(t, []string{"./listen-all.cjs:/etc/bunji/listen-all.cjs:ro"}, sqlVolumes(env["js"]))
	assert.Empty(t, WithoutHooks(env["js"]))

	if python, err := exec.LookPath("python3"); err == nil {
		site := filepath.Join(dir, "site")
		require.NoError(t, os.Mkdir(site, 0o750))
		require.NoError(t, os.Rename(filepath.Join(dir, sqlPythonName), filepath.Join(site, "sitecustomize.py")))
		cmd := exec.Command(python, "-c", "import socket; s = socket.socket(); s.bind(('127.0.0.1', 0)); "+
			"print(s.getsockname()[0]); p = s.getsockname()[1]; s.close(); s = socket.socket(); "+
			"s.bind(('localhost', p)); print(s.getsockname()[0])")
		cmd.Env = append(os.Environ(), "PYTHONPATH="+site, ListenEnv+"=1")
		out, err := cmd.Output()
		require.NoError(t, err)
		assert.Equal(t, []string{"127.0.0.1", "0.0.0.0"}, strings.Fields(string(out)),
			"a port chosen by the system stays")
	}
	if node, err := exec.LookPath("node"); err == nil {
		cmd := exec.Command(node, "--require", filepath.Join(dir, listenNodeName), "-e", "const s = require('http')."+
			"createServer(); s.listen(0, 'localhost', () => { console.log(s.address().address); s.close(); });")
		out, err := cmd.Output()
		require.NoError(t, err)
		assert.Equal(t, "0.0.0.0", strings.TrimSpace(string(out)))
	}
}
