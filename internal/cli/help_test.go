package cli_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/camtordev/camtidev/internal/cli"
)

var commandNames = []string{"init", "generate", "review", "package", "status", "cost"}

func TestHelp(t *testing.T) {
	tests := []struct {
		name string
		args []string
		lang string
	}{
		{"T-CLI-05.1 --help in spanish", []string{"--help"}, "es"},
		{"T-CLI-05.1 --help in english", []string{"--lang", "en", "--help"}, "en"},
		{"T-CLI-05.1 no arguments shows help", nil, "es"},
		{"T-CLI-05.1 help command", []string{"--lang=en", "help"}, "en"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t)
			code := h.run(tc.args...)

			assert.Equal(t, cli.ExitOK, code, h.stderr.String())
			out := h.stdout.String()
			for _, name := range commandNames {
				short := h.deps.Translator.T(tc.lang, "cli.cmd."+name+".short")
				assert.NotEqual(t, "cli.cmd."+name+".short", short, "missing translation")
				assert.Regexp(t, `(?m)^\s+`+name+`\s+`+short+`$`, out)
			}
			assert.NotContains(t, out, "cli.", "untranslated key in help output")
		})
	}
}

func TestHelpOfSubcommand(t *testing.T) {
	h := newHarness(t)
	code := h.run("--lang", "en", "status", "--help")

	assert.Equal(t, cli.ExitOK, code)
	assert.Contains(t, h.stdout.String(), "--json")
	assert.Contains(t, h.stdout.String(), "--lang")
	assert.NotContains(t, h.stdout.String(), "cli.")
}
