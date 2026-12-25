package sandbox_test

import (
	"crypto/rand"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/execution/sandbox"
)

func sourceTree(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, text := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		require.NoError(t, os.MkdirAll(filepath.Dir(p), 0o750))
		require.NoError(t, os.WriteFile(p, []byte(text), 0o600))
	}
	return dir
}

// CA-EJE-06.1: only the variables read without a default are required; a commented line, a test, a dependency, an
// assignment and a .env file name none. The settings are those of django-ecommerce, which has no .env.example.
func TestEJE06_1_RequiredVarsOfTheCode(t *testing.T) {
	dir := sourceTree(t, map[string]string{
		"shop/settings.py": "from decouple import config\nSECRET_KEY = config('SECRET_KEY')\n" +
			"DEBUG = config('DEBUG', cast=bool)\nPORT = config('EMAIL_PORT', default=587)\n# X = config('OLD')\n" +
			"HOST = os.environ['SITE_HOST']\n" +
			"os.environ['SET_HERE'] = '1'\nLANG = os.environ.get('LANG_CODE')\n",
		"shop/dev.py": "from .settings import *\nSTRIPE = config('STRIPE_TEST_PUBLIC_KEY')\n",
		"config/app.rb": "a = ENV.fetch(\"API_HOST\")\n" +
			"b = ENV.fetch(\"THREADS\") { 5 }\nc = ENV.fetch(\"C\", 1)\n",
		"tests/x.py":              "os.environ['IN_TESTS']\n",
		"venv/lib/x.py":           "os.environ['IN_VENV']\n",
		".env":                    "REAL_SECRET=never-read\n",
		"node_modules/gyp/gyp.py": "os.environ['IN_NODE']\n",
	})

	vars, err := sandbox.RequiredVars(dir, ".")

	require.NoError(t, err)
	assert.Equal(t, []sandbox.Var{{Key: "API_HOST"}, {Key: "DEBUG", Value: "False"}, {Key: "SECRET_KEY"},
		{Key: "SITE_HOST"}, {Key: "STRIPE_TEST_PUBLIC_KEY"}}, vars)
}

// CA-EJE-06.1: a required secret gets a new value; what has none is reported and not set, so the application still
// names it in its error; .env.example wins.
func TestEJE06_1_RequiredVarsInTheEnvironment(t *testing.T) {
	env, err := sandbox.GenerateEnv(sandbox.EnvInput{
		Example:  []sandbox.Var{{Key: "DEBUG", Value: "True"}},
		Required: []sandbox.Var{{Key: "DEBUG", Value: "False"}, {Key: "SECRET_KEY"}, {Key: "SITE_HOST"}},
	}, rand.Reader)

	require.NoError(t, err)
	assert.Equal(t, "True", env.Vars["DEBUG"])
	assert.Len(t, env.Vars["SECRET_KEY"], 64)
	assert.NotContains(t, env.Vars, "SITE_HOST")
	assert.Equal(t, []string{"SITE_HOST"}, env.Missing)
}

// CA-EJE-06.1: flasky stops without the name of its site, although it only uses it in production. It has no dot, so the
// session cookie of Flask gets no domain.
func TestEJE06_1_NameOfAFlaskSite(t *testing.T) {
	in := sandbox.EnvInput{Language: "python", Required: []sandbox.Var{{Key: "SERVER_NAME"}}}
	env, err := sandbox.GenerateEnv(in, rand.Reader)
	require.NoError(t, err)
	assert.Equal(t, "localhost", env.Vars["SERVER_NAME"])
	assert.Empty(t, env.Missing)

	in.Component = map[string]string{"SERVER_NAME": "tienda.test"}
	env, err = sandbox.GenerateEnv(in, rand.Reader)
	require.NoError(t, err)
	assert.Equal(t, "tienda.test", env.Vars["SERVER_NAME"], "what the dev answers wins")
}

// CA-EJE-06.1: config is only the function of python-decouple when the project imports it.
func TestEJE06_1_OtherConfigFunctionsAreNotVariables(t *testing.T) {
	vars, err := sandbox.RequiredVars(sourceTree(t, map[string]string{"app.py": "x = config('MODE')\n"}), ".")

	require.NoError(t, err)
	assert.Empty(t, vars)
}

// CA-EJE-06.1: a Prisma schema names the connection it needs, also when the project has no .env.example.
func TestEJE06_1_RequiredVarsOfAPrismaSchema(t *testing.T) {
	dir := sourceTree(t, map[string]string{"src/prisma/schema.prisma": "datasource db {\n" +
		"  provider = \"postgresql\"\n" +
		"  url = env(\"DATABASE_URL\")\n  // directUrl = env(\"OLD_URL\")\n}\n"})

	vars, err := sandbox.RequiredVars(dir, ".")

	require.NoError(t, err)
	assert.Equal(t, []sandbox.Var{{Key: "DATABASE_URL"}}, vars)
}

// CA-EJE-06.1: the credentials of a login provider that JavaScript reads are required, since passport stops without
// them; other variables, and the ones with a default, are not.
func TestEJE06_1_RequiredVarsOfAProviderInJavaScript(t *testing.T) {
	dir := sourceTree(t, map[string]string{"config/passport.js": "new G({ clientID: process.env.GOOGLE_CLIENT_ID,\n" +
		"  clientSecret: process.env.GOOGLE_CLIENT_SECRET })\n" +
		"const x = process.env.GITHUB_CLIENT_ID || 'demo'\napp.listen(process.env.PORT)\n"})

	vars, err := sandbox.RequiredVars(dir, ".")

	require.NoError(t, err)
	assert.Equal(t, []sandbox.Var{{Key: "GOOGLE_CLIENT_ID"}, {Key: "GOOGLE_CLIENT_SECRET"}}, vars)
}

// CA-EJE-06.1: the secret of the sessions is required too, since express-session fails in every page without it; the
// secret of a service that has a default is not (wde-online-shop).
func TestEJE06_1_RequiredSecretsInJavaScript(t *testing.T) {
	dir := sourceTree(t, map[string]string{"config/session.js": "secret: process.env.SESSION_SECRET,\n" +
		"user: process.env.MYSQL_USER,\nconst k = process.env.JWT_SECRET_KEY ?? 'x'\n"})

	vars, err := sandbox.RequiredVars(dir, ".")

	require.NoError(t, err)
	assert.Equal(t, []sandbox.Var{{Key: "SESSION_SECRET"}}, vars)
}

// CA-EJE-06.1: a Laravel application always gets its key, also when no file names it (online-voting-system).
func TestEJE06_1_KeyOfLaravelWithoutAnExample(t *testing.T) {
	dir := sourceTree(t, map[string]string{"artisan": "<?php\n"})
	required, err := sandbox.RequiredVars(dir, ".")
	require.NoError(t, err)

	env, err := sandbox.GenerateEnv(sandbox.EnvInput{Required: required, Language: "php"}, rand.Reader)

	require.NoError(t, err)
	assert.Contains(t, env.Vars["APP_KEY"], "base64:")
	assert.Equal(t, "stderr", env.Vars["LOG_CHANNEL"])
}

// CA-EJE-06.1: an application with NextAuth knows its own address, as its code joins it, and takes the one of each
// request for the browser (PhoneCareHub).
func TestEJE06_1_AddressForNextAuth(t *testing.T) {
	for page, want := range map[string]string{
		"fetch(`${process.env.NEXTAUTH_URL}api/faqs`)\n":  "http://localhost:8080/",
		"fetch(`${process.env.NEXTAUTH_URL}/api/faqs`)\n": "http://localhost:8080"} {
		dir := sourceTree(t, map[string]string{"package.json": `{"dependencies": {"next-auth": "^4.24.0"}}`,
			"src/app/page.tsx": page})
		required, err := sandbox.RequiredVars(dir, ".")
		require.NoError(t, err)

		env, err := sandbox.GenerateEnv(sandbox.EnvInput{Required: required, Language: "typescript", Port: 8080},
			rand.Reader)

		require.NoError(t, err)
		assert.Equal(t, want, env.Vars["NEXTAUTH_URL"])
		assert.Equal(t, "true", env.Vars["AUTH_TRUST_HOST"])
	}
}
