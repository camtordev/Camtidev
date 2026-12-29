package cascade_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/execution/cascade"
	"github.com/camtordev/bunji/internal/execution/executiontest"
)

// composeWithEnv is a project whose compose file takes variables from a file that never comes with it.
var composeWithEnv = map[string]string{
	"compose.yaml": "services:\n  app:\n    build: .\n    ports: [\"8080:8080\"]\n    env_file:\n      - .env\n" +
		"      - path: conf/more.env\n        required: true\n      - ../outside.env\n",
	"package.json": `{"name":"x","scripts":{"start":"node server.js"}}`,
	".env.example": "GREETING=hello there\nEMPTY=\n",
	"server.js":    "const key = process.env.SESSION_SECRET;\nrequire('http').createServer().listen(8080)\n",
	"conf/x.txt":   "",
}

// CA-EJE-01.1, CA-ING-01.2: the env file that a compose file names is written next to the isolated copy, which stays as
// it was, with the example of the project; one outside the project is not (BL-019).
func TestEJE01_1_EnvFileOfTheComposeIsWritten(t *testing.T) {
	src := project(t, composeWithEnv)

	res, err := cascade.Cascade{Launcher: &executiontest.Launcher{}}.Run(context.Background(), input(src))

	require.NoError(t, err)
	require.NotNil(t, res.Recipe.Compose)
	written := filepath.Join(src+"-work", "project-env")
	data, err := os.ReadFile(filepath.Join(written, ".env"))
	require.NoError(t, err)
	assert.Contains(t, string(data), "GREETING='hello there'\n")
	assert.Contains(t, string(data), "EMPTY=\n")
	assert.FileExists(t, filepath.Join(written, "conf", "more.env"))
	assert.NoFileExists(t, filepath.Join(src, ".env"))
	assert.NoFileExists(t, filepath.Join(src, "conf", "more.env"))
	assert.NoFileExists(t, filepath.Join(filepath.Dir(src), "outside.env"))
	assert.NoFileExists(t, filepath.Join(src+"-work", "outside.env"))
}

// CA-EJE-01.3: when the compose file fails, the next way to start the project does not find that file.
func TestEJE01_3_EnvFileOfAFailedComposeIsRemoved(t *testing.T) {
	src := project(t, composeWithEnv)
	l := &executiontest.Launcher{UpErrors: []error{startFailure("boom")}}

	res, err := cascade.Cascade{Launcher: l}.Run(context.Background(), input(src))

	require.NoError(t, err)
	assert.Nil(t, res.Recipe.Compose)
	assert.NoFileExists(t, filepath.Join(src, ".env"))
}
