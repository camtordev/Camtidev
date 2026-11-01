package cli_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/camtordev/camtidev/internal/cli"
)

func TestLanguageOfMessages(t *testing.T) {
	tests := []struct {
		name     string
		defLang  string
		args     []string
		contains string
	}{
		{"T-CLI-06.1 known error in english", "es", []string{"--lang", "en", "generate"},
			`the "generate" command is not implemented yet`},
		{"T-CLI-06.1 known error in english with = form", "es", []string{"generate", "--lang=en"},
			`the "generate" command is not implemented yet`},
		{"T-CLI-06.1 known error in spanish", "es", []string{"generate"},
			`el comando "generate" aún no está implementado`},
		{"T-CLI-06.1 default language english", "en", []string{"status"}, "no run has been recorded"},
		{"T-CLI-06.1 unknown language lists available", "en", []string{"--lang", "xx", "status"},
			`unknown language "xx"; available: en, es`},
		{"T-CLI-06.1 unknown command in english", "en", []string{"stauts"}, `unknown command "stauts"`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t)
			h.deps.Lang = tc.defLang
			assert.Equal(t, cli.ExitUsage, h.run(tc.args...))
			assert.Contains(t, h.stderr.String(), tc.contains)
		})
	}
}

func TestUnknownCommandSuggestion(t *testing.T) {
	h := newHarness(t)
	h.deps.Lang = "en"
	h.run("stauts")
	assert.Contains(t, h.stderr.String(), "status")
}

func TestNewLanguageInCLI(t *testing.T) {
	t.Run("T-CLI-06.3 pt file makes --lang pt available", func(t *testing.T) {
		h := newHarness(t)
		h.deps.Translator = catalogWithPT(t)

		assert.Equal(t, cli.ExitOK, h.run("--lang", "pt", "--help"), h.stderr.String())
		assert.Contains(t, h.stdout.String(), "Mostra o estado da última execução")
	})
}
