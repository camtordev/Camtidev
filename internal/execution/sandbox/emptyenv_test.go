package sandbox

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEJE02_EmptyEnvFile(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, writeEmptyEnvFile(dir, map[string]map[string]string{"web": {}}))
	assert.NoFileExists(t, filepath.Join(dir, envFileName))

	env := map[string]string{EnvFileEnv: "1", "PORT": "8080"}
	require.NoError(t, writeEmptyEnvFile(dir, map[string]map[string]string{"api": env}))
	assert.FileExists(t, filepath.Join(dir, envFileName))
	assert.Equal(t, []string{"./empty.env:/app/.env:ro"}, hookVolumes(env))
	assert.Equal(t, map[string]string{"PORT": "8080"}, WithoutHooks(env))
}

func TestEJE02_VariablesOfTheDotenvOfJava(t *testing.T) {
	r := required{unset: map[string]string{}}
	r.scan(".java", "String a = dotenv.get(\"JWT_SECRET\");\nString b = dotenv.get(\"MODE\", \"dev\");\n")
	assert.Equal(t, map[string]string{"JWT_SECRET": ""}, r.unset)
}

func TestSIM05_AddressOfTheStorageWithTheFormOfTheExample(t *testing.T) {
	assert.Equal(t, "http://s3:9090", storageAddress(""))
	assert.Equal(t, "http://s3:9090", storageAddress("https://s3.amazonaws.com"))
	assert.Equal(t, "s3:9090", storageAddress("localhost:9000"))
	assert.Equal(t, "s3", storageAddress("localhost"))
}
