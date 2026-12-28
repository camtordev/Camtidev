package cascade_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/execution/cascade"
	"github.com/camtordev/bunji/internal/execution/executiontest"
)

// Encargo 4: when the component does not know how to start and nothing repairs it, the dev is asked how it starts; the
// answer goes to the recipe. With nobody in front the run ends with ErrNeedsAnswer.
func TestEJE04_AsksHowItStarts(t *testing.T) {
	fail := startFailure("Error: Cannot find module '/app/index.js'\n    at Module._resolveFilename\n")
	l := &executiontest.Launcher{UpErrors: []error{fail}}
	asker := &executiontest.Asker{Answers: map[string]string{"command.app": "node src/main.js"}}

	res, err := cascade.Cascade{Launcher: l, Asker: asker}.Run(context.Background(), input(project(t, nodeApp)))

	require.NoError(t, err)
	require.Len(t, asker.Asked, 1)
	assert.Equal(t, cascade.KindCommand, asker.Asked[0].Kind)
	assert.Contains(t, asker.Asked[0].Error, "Cannot find module '/app/index.js'")
	assert.Equal(t, "node src/main.js", res.Recipe.Components[0].BuildEnv["RAILPACK_START_CMD"])
	assert.Equal(t, "node src/main.js", res.Recipe.Answers["command.app"])

	l = &executiontest.Launcher{UpErrors: []error{fail}}
	_, err = cascade.Cascade{Launcher: l}.Run(context.Background(), input(project(t, nodeApp)))
	assert.ErrorIs(t, err, cascade.ErrNeedsAnswer)
}
