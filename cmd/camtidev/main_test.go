package main

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/camtordev/camtidev/internal/cli"
)

func TestRun(t *testing.T) {
	tests := []struct {
		name     string
		args     []string
		want     cli.ExitCode
		contains string
	}{
		{"T-CLI-05.1 help lists the commands", []string{"--help"}, cli.ExitOK, "generate"},
		{"T-CLI-05.2-U usage error", []string{"--nope"}, cli.ExitUsage, "--nope"},
		{"T-CLI-06.1 english error", []string{"--lang", "en", "review"}, cli.ExitUsage, "not implemented yet"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			assert.Equal(t, tc.want, run(tc.args, &stdout, &stderr))
			assert.Contains(t, stdout.String()+stderr.String(), tc.contains)
		})
	}
}
