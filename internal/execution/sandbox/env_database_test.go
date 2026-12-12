package sandbox_test

import (
	"crypto/rand"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

// T-DAT-01.3 (U): whatever the project, config.yml or the recipe say about the database, the application gets the
// connection of the sandbox database (CA-DAT-01.3).
func TestDAT01_3_ExternalDatabaseIsIgnored(t *testing.T) {
	rc := recipe.Recipe{Services: []recipe.Service{{Name: "db", Kind: recipe.KindDatabase, Engine: "mysql",
		Image: "mysql@sha256:x", Port: 3306}}}
	example := []sandbox.Var{{Key: "DB_HOST", Value: "prod-db.example.com"}, {Key: "DB_DATABASE", Value: "prod"},
		{Key: "DATABASE_URL", Value: "mysql://root:pw@prod-db.example.com/prod"}}
	in := sandbox.EnvInput{Example: example, Recipe: rc, Language: "php",
		Config:    map[string]string{"DB_HOST": "10.0.0.5", "DB_PASSWORD": "real-password"},
		Component: map[string]string{"DB_USERNAME": "root", "DATABASE_URL": "mysql://root@elsewhere/x"}}

	env, err := sandbox.GenerateEnv(in, rand.Reader)

	require.NoError(t, err)
	assert.Equal(t, "db", env.Vars["DB_HOST"])
	assert.Equal(t, sandbox.DBName, env.Vars["DB_DATABASE"])
	assert.Equal(t, sandbox.DBUser, env.Vars["DB_USERNAME"])
	assert.Equal(t, sandbox.DBPassword, env.Vars["DB_PASSWORD"])
	assert.Equal(t, "mysql://sandbox:sandbox@db:3306/app", env.Vars["DATABASE_URL"])
	for k, v := range env.Vars {
		assert.NotContains(t, v, "example.com", k)
		assert.NotContains(t, v, "10.0.0.5", k)
	}
}
