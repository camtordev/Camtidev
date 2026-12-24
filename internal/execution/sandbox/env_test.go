package sandbox_test

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

const laravelExample = `APP_NAME=Laravel
APP_KEY=
# DB_HOST=commented
DB_CONNECTION=mysql
DB_HOST=127.0.0.1
DB_PASSWORD=
MAIL_MAILER=log
MAIL_HOST=127.0.0.1
MAIL_PORT=2525
MAIL_FROM_NAME="${APP_NAME}"
LITERAL='${APP_NAME}'
JWT_SECRET=change-me
SUPPORT_EMAIL=
NOTE=value # trailing comment
`

func TestParseDotenv(t *testing.T) {
	vars := sandbox.ParseDotenv([]byte(laravelExample))
	got := map[string]string{}
	for _, v := range vars {
		got[v.Key] = v.Value
	}
	assert.Equal(t, "127.0.0.1", got["DB_HOST"], "commented-out lines are ignored")
	assert.Equal(t, "Laravel", got["MAIL_FROM_NAME"], "double quotes interpolate earlier variables")
	assert.Equal(t, "${APP_NAME}", got["LITERAL"], "single quotes are literal")
	assert.Equal(t, "value", got["NOTE"])
	assert.Equal(t, "APP_NAME", vars[0].Key, "file order is kept")
}

func sandboxRecipe() recipe.Recipe {
	db, _ := sandbox.DatabaseService("mysql")
	return recipe.Recipe{Services: []recipe.Service{db, sandbox.MailCatcher()}}
}

// TestEJE06_GenerateEnv checks the generated environment of CA-EJE-06.1: sandbox database, new
// application keys and mail to the catcher.
func TestEJE06_GenerateEnv(t *testing.T) {
	in := sandbox.EnvInput{Example: sandbox.ParseDotenv([]byte(laravelExample)), Language: "php", Port: 8080,
		Recipe: sandboxRecipe(), Config: map[string]string{"APP_NAME": "Demo"},
		Component: map[string]string{"SUPPORT_EMAIL": "help@example.test"}}
	env, err := sandbox.GenerateEnv(in, rand.Reader)
	require.NoError(t, err)
	v := env.Vars
	key, ok := strings.CutPrefix(v["APP_KEY"], "base64:")
	require.True(t, ok, "Laravel APP_KEY format")
	raw, err := base64.StdEncoding.DecodeString(key)
	require.NoError(t, err)
	assert.Len(t, raw, 32)
	assert.NotEqual(t, "change-me", v["JWT_SECRET"], "application keys are always new")
	assert.Len(t, v["JWT_SECRET"], 64)
	assert.Equal(t, map[string]string{"DB_CONNECTION": "mysql", "DB_HOST": "db", "DB_PORT": "3306",
		"DB_DATABASE": sandbox.DBName, "DB_USERNAME": sandbox.DBUser, "DB_PASSWORD": sandbox.DBPassword},
		pick(v, "DB_CONNECTION", "DB_HOST", "DB_PORT", "DB_DATABASE", "DB_USERNAME", "DB_PASSWORD"))
	assert.Equal(t, map[string]string{"MAIL_MAILER": "smtp", "MAIL_HOST": "mail", "MAIL_PORT": "1025"},
		pick(v, "MAIL_MAILER", "MAIL_HOST", "MAIL_PORT"))
	assert.Equal(t, "8080", v["PORT"])
	assert.Equal(t, "Demo", v["APP_NAME"], "config.yml wins over .env.example")
	assert.Equal(t, "help@example.test", v["SUPPORT_EMAIL"], "the recipe wins")
	assert.Equal(t, []string{"APP_KEY", "JWT_SECRET"}, env.Generated)
	assert.Empty(t, env.Missing)

	again, err := sandbox.GenerateEnv(in, rand.Reader)
	require.NoError(t, err)
	assert.NotEqual(t, v["APP_KEY"], again.Vars["APP_KEY"], "each environment gets a new key")
}

func TestGenerateEnvMissingAndSpring(t *testing.T) {
	pg, _ := sandbox.DatabaseService("postgresql")
	in := sandbox.EnvInput{Example: sandbox.ParseDotenv([]byte("SUPPORT_EMAIL=\nDATABASE_URL=\n")), Language: "java",
		Recipe: recipe.Recipe{Services: []recipe.Service{pg}}}
	env, err := sandbox.GenerateEnv(in, bytes.NewReader(make([]byte, 64)))
	require.NoError(t, err)
	assert.Equal(t, []string{"SUPPORT_EMAIL"}, env.Missing)
	assert.Equal(t, "jdbc:postgresql://db:5432/app", env.Vars["SPRING_DATASOURCE_URL"])
	assert.Equal(t, "postgresql://sandbox:sandbox@db:5432/app", env.Vars["DATABASE_URL"])
}

func pick(m map[string]string, keys ...string) map[string]string {
	out := map[string]string{}
	for _, k := range keys {
		out[k] = m[k]
	}
	return out
}

// HU-EJE-06: Laravel does not use the configuration that the build cached without the variables of the sandbox; another
// PHP application gets no variable that it does not know.
func TestEJE06_LaravelReadsTheVariablesOfTheSandbox(t *testing.T) {
	env := func(example string) map[string]string {
		in := sandbox.EnvInput{Example: sandbox.ParseDotenv([]byte(example)), Language: "php"}
		got, err := sandbox.GenerateEnv(in, rand.Reader)
		require.NoError(t, err)
		return got.Vars
	}

	assert.Equal(t, "/tmp/bunji-laravel-config.php", env("APP_KEY=\nDB_HOST=127.0.0.1\n")["APP_CONFIG_CACHE"])
	assert.NotContains(t, env("DB_HOST=127.0.0.1\n"), "APP_CONFIG_CACHE")
}
