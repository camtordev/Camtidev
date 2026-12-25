package adapter_test

import (
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/analysis/adapter"
)

// HU-ANA-02: a long script of an introspection may be in a file of its own, the last argument of its command.
func TestANA02_ScriptOfAnIntrospection(t *testing.T) {
	files := fstest.MapFS{"introspection/checks.py": {Data: []byte("print(1)\n")},
		"introspection/a.yaml": {Data: []byte("introspections:\n" +
			"  - {frameworks: [x], parser: json-routes, command_file: checks.py, command: [sh, -c, a]}\n" +
			"  - {frameworks: [y], parser: json-routes, command_file: lost.py, command: [sh, -c, a]}\n")}}

	got, problems := adapter.Introspections(files)

	require.Len(t, got, 1)
	assert.Equal(t, []string{"sh", "-c", "a", "print(1)\n"}, got[0].Introspection.Command)
	require.Len(t, problems, 1)
	assert.Contains(t, problems[0].Reason, "lost.py")
}
