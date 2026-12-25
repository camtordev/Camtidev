package springcode_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/analysis/springcode"
)

// HU-ANA-03: the constants where the annotations take their limits from (fredbet).
func TestANA03_Constants(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "Limits.java"), []byte("public interface Limits {\n"+
		"  public static final int NAME_MAX = 1_200;\n  String CODE = \"[a-z]\\\\d\";\n"+
		"  static final int OTHER = NAME_MAX + 1;\n  int notOne = 3;\n}\n"), 0o600))

	got, err := springcode.Constants(context.Background(), dir, ".")

	require.NoError(t, err)
	assert.Equal(t, map[string]string{"Limits.NAME_MAX": "1200", "Limits.CODE": `[a-z]\d`}, got)
}
