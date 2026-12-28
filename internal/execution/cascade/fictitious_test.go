package cascade_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/execution/cascade"
	"github.com/camtordev/bunji/internal/execution/executiontest"
	"github.com/camtordev/bunji/internal/execution/recipe"
)

var settingsApp = map[string]string{
	"requirements.txt": "Flask==3.0.0\n",
	"app.py": "import os\nfrom flask import Flask\napp = Flask(__name__)\n" +
		"SITE_NAME = os.environ['SITE_NAME']\nAPI_URL = os.environ['PAYMENTS_API_URL']\n" +
		"DEBUG = os.environ['DEBUG']\nUPLOAD_LIMIT = os.environ['UPLOAD_LIMIT']\n" +
		"DB = os.environ['DATABASE_HOST']\nMONGO = os.environ['MONGO_URI']\nCACHE = os.environ['REDIS_PORT']\n" +
		"KEY = os.environ['SECRET_KEY']\nMAIL = os.environ['SUPPORT_EMAIL']\n",
}

// E-95: the variables that the code requires and nothing fills get a fictitious value before the first build, all at
// once; the ones of a database and the ports never do, and the secrets keep the random value of the sandbox.
func TestE95_RequiredVariablesGetAFictitiousValue(t *testing.T) {
	l := &executiontest.Launcher{}

	_, err := cascade.Cascade{Launcher: l}.Run(context.Background(), input(project(t, settingsApp)))

	require.NoError(t, err)
	require.Len(t, l.Built, 1, "nothing is discovered start after start")
	env := l.Built[0].Components[0].Env
	assert.Equal(t, "bunji-placeholder", env["SITE_NAME"])
	assert.Equal(t, "http://bunji-placeholder.invalid", env["PAYMENTS_API_URL"])
	assert.Equal(t, "0", env["DEBUG"])
	assert.Equal(t, "60", env["UPLOAD_LIMIT"])
	assert.Equal(t, "placeholder@example.test", env["SUPPORT_EMAIL"])
	for _, name := range []string{"DATABASE_HOST", "MONGO_URI", "REDIS_PORT", "SECRET_KEY"} {
		assert.NotContains(t, env, name)
	}
}

// E-95: an answer of the dev that the recipe keeps wins over the fictitious value.
func TestE95_AnswerOfTheDevWins(t *testing.T) {
	l := &executiontest.Launcher{}
	in := input(project(t, settingsApp))
	in.Previous = &recipe.Recipe{Version: 1, Answers: map[string]string{"env.SITE_NAME": "Tienda"}}

	_, err := cascade.Cascade{Launcher: l}.Run(context.Background(), in)

	require.NoError(t, err)
	assert.Equal(t, "Tienda", l.Built[0].Components[0].Env["SITE_NAME"])
}
