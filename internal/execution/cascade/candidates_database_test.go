package cascade_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/execution/cascade"
	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

// HU-EJE-03 (E-116): a build that asks for the address of the database gets the one of the sandbox, the same that the
// application gets when it starts; without a database in the recipe Bunji invents none.
func TestEJE03_AddressOfTheDatabaseToBuild(t *testing.T) {
	const prisma = "> prisma generate\nPrismaConfigEnvError: Missing required environment variable: DATABASE_URL\n" +
		"npm error code 1\n"
	postgres := []recipe.Service{{Name: "db", Kind: recipe.KindDatabase, Engine: sandbox.EnginePostgres,
		Image: "postgres:16", Port: 5432}}
	in := guided{"javascript", map[string]string{"package.json": `{"name":"x"}`}, postgres, sandbox.StageBuild, prisma}
	guide := cascade.NewGuide(nil, nil, nil)

	next, ok, _ := in.next(t, guide)

	require.True(t, ok)
	assert.Equal(t, []string{"database:DATABASE_URL"}, guide.Entries()[0].Offered)
	c, _ := next.Component("app")
	assert.Equal(t, "postgresql://"+sandbox.DBUser+":"+sandbox.DBPassword+"@db:5432/"+sandbox.DBName,
		c.BuildEnv["DATABASE_URL"])

	in.services = nil
	_, ok, _ = in.next(t, cascade.NewGuide(nil, nil, nil))
	assert.False(t, ok, "no address without a database")
}

// HU-EJE-03 (E-118): a library that refuses a missing key without naming its variable: the variables that the code
// of the trace reads without a value get one, with the shape that the library checks, and none of a real account.
func TestEJE03_KeysThatALibraryRequires(t *testing.T) {
	const log = "/app/node_modules/twilio/lib/rest/Twilio.js:31\n        throw new Error(\"username is required\");\n" +
		"Error: username is required\n    at new Twilio (/app/node_modules/twilio/lib/rest/Twilio.js:31:15)\n" +
		"    at Object.<anonymous> (/app/src/services/sms.js:4:16)\n"
	in := guided{"javascript", map[string]string{"package.json": `{"name":"x"}`,
		"src/services/sms.js": "const twilio = require('twilio');\n\nconst client = twilio(\n" +
			"  process.env.TWILIO_ACCOUNT_SID, process.env.TWILIO_AUTH_TOKEN);\nmodule.exports = client;\n" +
			"\n\n\n\nconst far = process.env.FAR_AWAY;\n"}, nil, sandbox.StageStart, log}
	guide := cascade.NewGuide(nil, nil, nil)

	next, ok, _ := in.next(t, guide)

	require.True(t, ok)
	assert.Equal(t, []string{"code-env:TWILIO_ACCOUNT_SID,TWILIO_AUTH_TOKEN"}, guide.Entries()[0].Offered)
	c, _ := next.Component("app")
	assert.Regexp(t, `^AC0{32}$`, c.Env["TWILIO_ACCOUNT_SID"])
	assert.NotContains(t, c.Env, "FAR_AWAY")
}
