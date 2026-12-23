package cascade

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

// HU-EJE-01: an application on MongoDB (Mongoose, the MongoDB drivers) gets a MongoDB in the sandbox, as an
// auxiliary service the SQL data stage leaves alone, and the recipe with it is valid. Before, Mybrary,
// hackathon-starter, node-express-mongoose-demo and storybooks had no database and could not start.
func TestEJE01_MongoApplicationGetsItsDatabase(t *testing.T) {
	rep := Report{Components: []Component{{Path: ".", Language: "javascript", Framework: "express", Port: 3000}},
		Databases: []string{"mongodb"}}
	rc, err := draftRailpack(rep, "p")
	require.NoError(t, err)
	require.Len(t, rc.Services, 1)
	db := rc.Services[0]
	assert.Equal(t, sandbox.DBService, db.Name)
	assert.Equal(t, sandbox.EngineMongo, db.Engine)
	assert.Equal(t, recipe.KindOther, db.Kind, "not a database of the SQL data stage")
	assert.Contains(t, db.Image, "@sha256:", "pinned by digest")

	path := filepath.Join(t.TempDir(), recipe.FileName)
	require.NoError(t, recipe.Save(path, rc))
	_, err = recipe.Load(path)
	require.NoError(t, err)
}

// The engines come sorted by name: MongoDB never takes the place of the SQL database beside it.
func TestEJE01_MongoBesideSQLKeepsTheSQLDatabase(t *testing.T) {
	rep := Report{Components: []Component{{Path: ".", Language: "javascript", Port: 3000}},
		Databases: []string{"mongodb", "postgresql"}}
	rc, err := draftRailpack(rep, "p")
	require.NoError(t, err)
	assert.Equal(t, []string{sandbox.DBService, sandbox.MongoName}, serviceNames(rc))
	assert.Equal(t, sandbox.EnginePostgres, rc.Services[0].Engine)
	assert.Equal(t, recipe.KindDatabase, rc.Services[0].Kind)
}
