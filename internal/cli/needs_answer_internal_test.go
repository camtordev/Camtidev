package cli

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	i18nfiles "github.com/camtordev/bunji/i18n"
	"github.com/camtordev/bunji/internal/execution"
	"github.com/camtordev/bunji/internal/i18n"
)

// HU-CLI-03 (encargo final, tarea 11): a run that stops for a question says what happened, in which component, why
// and what the dev can do, with the place of the logs.
func TestCLI03_StoppedForAnAnswer(t *testing.T) {
	q := execution.Question{ID: "build.app", Component: "app", Error: "ModuleNotFoundError: No module named 'flask'"}
	got := targetError("/ws", &execution.QuestionError{Question: q})

	var ue *UserError
	require.ErrorAs(t, got, &ue)
	catalog, err := i18n.New(i18nfiles.Files())
	require.NoError(t, err)
	for _, lang := range []string{"es", "en"} {
		text := catalog.T(lang, ue.Key, ue.Args...)
		for _, want := range []string{"app", `"build.app"`, "ModuleNotFoundError", "build.app: <", logsDir("/ws")} {
			assert.Contains(t, text, want, lang)
		}
		assert.NotContains(t, text, "%!", lang)
	}
}
