package sandbox

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/execution/recipe"
)

// CA-EJE-06.1: a value that only says what goes there is none, and the secret made for it is a number too: an
// application of the survey reads int(API_KEY).
func TestEJE06_1_Placeholders(t *testing.T) {
	example := ParseDotenv([]byte("export API_KEY=<CLOUDINARY_API_KEY>\nEMAIL='<EMAIL>'\nHTML=<b>hi</b>\n"))

	env, err := GenerateEnv(EnvInput{Example: example}, bytes.NewReader(bytes.Repeat([]byte{7}, 64)))

	require.NoError(t, err)
	assert.Equal(t, "<b>hi</b>", env.Vars["HTML"])
	assert.Equal(t, []string{"EMAIL"}, env.Missing)
	_, err = strconv.Atoi(env.Vars["API_KEY"][:18])
	assert.NoError(t, err)
	assert.Len(t, env.Vars["API_KEY"], 64)
}

// CA-DAT-01.3: an application that reads DATABASE_URL without a default gets the address of the sandbox, also when no
// example file names it. A default stays, and without a database nothing is asked.
func TestDAT01_3_DatabaseURLOfTheCode(t *testing.T) {
	db, ok := DatabaseService(EnginePostgres)
	require.True(t, ok)
	for code, want := range map[string]bool{
		"DATABASES = {'default': env.db()}":                                   true,
		"DATABASES = {'default': dj_database_url.config(conn_max_age=5)}":     true,
		"url = os.getenv('DATABASE_URL')":                                     true,
		"dj_database_url.config(default='sqlite:///db.sqlite3')":              false,
		"url = os.environ.get('DATABASE_URL') or 'sqlite:///x.db'":            false,
		"url = os.getenv('DATABASE_URL', 'mysql+pymysql://root@localhost/x')": false,
		"# url = os.getenv('DATABASE_URL')":                                   false,
	} {
		dir := t.TempDir()
		require.NoError(t, os.WriteFile(filepath.Join(dir, "settings.py"), []byte(code+"\n"), 0o600))
		vars, err := RequiredVars(dir, ".")
		require.NoError(t, err)

		env, err := GenerateEnv(EnvInput{Required: vars, Recipe: recipe.Recipe{Services: []recipe.Service{db}}},
			bytes.NewReader(nil))
		require.NoError(t, err)
		assert.Equal(t, want, env.Vars["DATABASE_URL"] != "", code)

		env, err = GenerateEnv(EnvInput{Required: vars}, bytes.NewReader(nil))
		require.NoError(t, err)
		assert.Empty(t, env.Missing, code)
		assert.NotContains(t, env.Vars, "DATABASE_URL", code)
	}
}

// CA-DAT-01.3: the parts of the address of the database get the ones of the sandbox under any name, and other stores
// keep theirs. The sandbox opens the application at 127.0.0.1, which the hosts of the example must allow.
func TestDAT01_3_OtherNamesOfTheDatabase(t *testing.T) {
	db, ok := DatabaseService(EnginePostgres)
	require.True(t, ok)
	example := ParseDotenv([]byte("DB_NAME=x\nDB_USER=me\nDB_USER_PASSWORD=<PASS>\nPOSTGRES_DB=y\nMYSQL_PORT=1\n" +
		"PGHOST=elsewhere\nREDIS_DB=0\nAPP_NAME=shop\nUSER_NAME=ana\n" +
		"DJANGO_ALLOWED_HOSTS=a.com,b.com\nALLOWED_HOSTS=*\n"))

	env, err := GenerateEnv(EnvInput{Example: example, Recipe: recipe.Recipe{Services: []recipe.Service{db}}},
		bytes.NewReader(bytes.Repeat([]byte{7}, 64)))

	require.NoError(t, err)
	for k, want := range map[string]string{"DB_NAME": DBName, "DB_USER": DBUser, "DB_USER_PASSWORD": DBPassword,
		"POSTGRES_DB": DBName, "MYSQL_PORT": "5432", "PGHOST": "db", "REDIS_DB": "0", "APP_NAME": "shop",
		"USER_NAME": "ana", "DJANGO_ALLOWED_HOSTS": "a.com,b.com,127.0.0.1", "ALLOWED_HOSTS": "*"} {
		assert.Equal(t, want, env.Vars[k], k)
	}
}
