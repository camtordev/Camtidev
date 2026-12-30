package sandbox_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

// CA-DAT-01.3: every address of the database points to the one of the sandbox, whatever its name: the ones that a
// Prisma schema declares and the ones whose example is an address of that engine (Gas-Agency-System).
func TestDAT01_3_EveryAddressOfTheDatabase(t *testing.T) {
	src := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(src, "schema.prisma"), []byte("datasource db {\n"+
		"  url       = env(\"DATABASE_URL\")\n  directUrl = env(\"DIRECT_URL\")\n}\n"), 0o600))
	required, err := sandbox.RequiredVars(src, ".")
	require.NoError(t, err)
	db, ok := sandbox.DatabaseService("postgresql")
	require.True(t, ok)

	env, err := sandbox.GenerateEnv(sandbox.EnvInput{Required: required, Example: []sandbox.Var{
		{Key: "WAREHOUSE", Value: "postgres+asyncpg://me:x@db.example.com/w"},
		{Key: "OLD_STORE", Value: "mysql://me:x@db.example.com/w"}},
		Recipe: recipe.Recipe{Services: []recipe.Service{db}}}, strings.NewReader(strings.Repeat("x", 4096)))

	require.NoError(t, err)
	assert.Equal(t, "postgresql://sandbox:sandbox@db:5432/app", env.Vars["DIRECT_URL"])
	assert.Equal(t, env.Vars["DATABASE_URL"], env.Vars["DIRECT_URL"])
	assert.Equal(t, "postgres+asyncpg://sandbox:sandbox@db:5432/app", env.Vars["WAREHOUSE"])
	assert.Equal(t, "mysql://me:x@db.example.com/w", env.Vars["OLD_STORE"], "of another engine")
}

// CA-EJE-06.1: an example saved by PowerShell is in UTF-16.
func TestEJE06_1_ExampleInUTF16(t *testing.T) {
	src, data := t.TempDir(), []byte{0xff, 0xfe}
	for _, u := range utf16.Encode([]rune("NAME=año\r\nPORT=80\r\n")) {
		data = append(data, byte(u), byte(u>>8))
	}
	require.NoError(t, os.WriteFile(filepath.Join(src, ".env.example"), data, 0o600))

	vars, err := sandbox.ReadExample(src, ".")

	require.NoError(t, err)
	assert.Equal(t, []sandbox.Var{{Key: "NAME", Value: "año"}, {Key: "PORT", Value: "80"}}, vars)
}

func TestEJE02_AddressOfSpringWithItsOwnName(t *testing.T) {
	src := t.TempDir()
	write := func(name, text string) {
		file := filepath.Join(src, name)
		require.NoError(t, os.MkdirAll(filepath.Dir(file), 0o750))
		require.NoError(t, os.WriteFile(file, []byte(text), 0o600))
	}
	write("src/main/java/User.java", "import jakarta.persistence.Entity;\n")
	write("src/main/java/App.java", "System.setProperty(\"DB_URL\", dotenv.get(\"DB_URL\"));\n")
	write("src/main/resources/application.properties",
		"spring.datasource.url=${DB_URL}?createDatabaseIfNotExist=true\n"+
			"callback.url=${SITE_URL}\n")
	required, err := sandbox.RequiredVars(src, ".")
	require.NoError(t, err)
	env, err := sandbox.GenerateEnv(sandbox.EnvInput{Required: required, Language: "java", Recipe: recipe.Recipe{
		Services: []recipe.Service{{Name: "db", Kind: recipe.KindDatabase, Engine: sandbox.EngineMySQL, Port: 3306}}}},
		strings.NewReader(strings.Repeat("x", 256)))
	require.NoError(t, err)
	assert.Equal(t, "jdbc:mysql://db:3306/"+sandbox.DBName, env.Vars["DB_URL"])
	assert.NotContains(t, env.Vars, "SITE_URL")
}

func TestEJE02_PartsOfTheAddressWithAnyName(t *testing.T) {
	src := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(src, "settings.py"), []byte("DATABASES = {\"default\": {\n"+
		"    \"NAME\": os.environ.get(\"NAME\"),\n    'USER': config('WHO', default='me'),\n"+
		"    'HOST': os.getenv('WHERE'),\n}}\nMAIL_PORT = int(os.getenv(\"MAIL_PORT\"))\n"+
		"N = int(os.getenv(\"N\", 3))\n"), 0o600))
	required, err := sandbox.RequiredVars(src, ".")
	require.NoError(t, err)
	env, err := sandbox.GenerateEnv(sandbox.EnvInput{Required: required, Language: "python", Recipe: recipe.Recipe{
		Services: []recipe.Service{{Name: "db", Kind: recipe.KindDatabase, Engine: sandbox.EnginePostgres,
			Port: 5432}}}},
		strings.NewReader(strings.Repeat("x", 256)))
	require.NoError(t, err)
	assert.Equal(t, sandbox.DBName, env.Vars["NAME"])
	assert.Equal(t, sandbox.DBUser, env.Vars["WHO"])
	assert.Equal(t, "db", env.Vars["WHERE"])
	assert.NotEmpty(t, env.Vars["MAIL_PORT"])
	assert.NotContains(t, env.Vars, "N")
}

func TestEJE02_AddressOfTheDatabaseOfRails(t *testing.T) {
	src := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(src, "config"), 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(src, "config", "database.yml"), []byte("development:\n"+
		"  url: <%= ENV[\"DEV_DATABASE_URL\"] %>\n  password: <%= ENV.fetch('SECRET_ONE') { 'x' } %>\n"), 0o600))
	required, err := sandbox.RequiredVars(src, ".")
	require.NoError(t, err)
	env, err := sandbox.GenerateEnv(sandbox.EnvInput{Required: required, Language: "ruby", Recipe: recipe.Recipe{
		Services: []recipe.Service{{Name: "db", Kind: recipe.KindDatabase, Engine: sandbox.EngineMySQL, Port: 3306}}}},
		strings.NewReader(strings.Repeat("x", 256)))
	require.NoError(t, err)
	assert.Equal(t, "mysql2://sandbox:sandbox@db:3306/app", env.Vars["DEV_DATABASE_URL"])
	assert.Equal(t, sandbox.DBPassword, env.Vars["SECRET_ONE"])
}
