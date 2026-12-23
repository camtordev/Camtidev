package sandbox_test

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

// The MongoDB connection always points to the sandbox, whatever the project or config.yml say (as CA-DAT-01.3 for
// SQL); DATABASE_URL changes only when it is a MongoDB address or empty.
func TestEJE01_MongoConnectionPointsToTheSandbox(t *testing.T) {
	rc := recipe.Recipe{Services: []recipe.Service{sandbox.MongoService(sandbox.DBService)}}
	env, err := sandbox.GenerateEnv(sandbox.EnvInput{Recipe: rc,
		Example: []sandbox.Var{{Key: "MONGO_URI", Value: "mongodb+srv://user:pw@cluster.example.net/app"}},
		Config:  map[string]string{"MONGODB_URL": "mongodb://elsewhere/x"}}, bytes.NewReader(make([]byte, 256)))
	require.NoError(t, err)
	want := "mongodb://db:27017/" + sandbox.DBName
	for _, k := range []string{"MONGO_URI", "MONGODB_URI", "MONGO_URL", "MONGODB_URL", "DATABASE_URL"} {
		assert.Equal(t, want, env.Vars[k], k)
	}

	sql := recipe.Recipe{Services: []recipe.Service{sandbox.MongoService(sandbox.MongoName)}}
	env, err = sandbox.GenerateEnv(sandbox.EnvInput{Recipe: sql,
		Config: map[string]string{"DATABASE_URL": "postgresql://u:p@db/app"}}, bytes.NewReader(make([]byte, 256)))
	require.NoError(t, err)
	assert.Equal(t, "postgresql://u:p@db/app", env.Vars["DATABASE_URL"], "a SQL DATABASE_URL is kept")
	assert.Equal(t, "mongodb://mongo:27017/"+sandbox.DBName, env.Vars["MONGO_URI"])
}
