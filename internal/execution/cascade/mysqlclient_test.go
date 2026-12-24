package cascade

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// CA-DAT-01.3: the package mysql of Node does not know the password method of MySQL 8, so its database accepts the one
// before; with any other client the database starts as always.
func TestDAT01_3_OldMySQLClientOfNode(t *testing.T) {
	for name, old := range map[string]bool{"mysql": true, "mysql2": false} {
		dir := t.TempDir()
		require.NoError(t, os.WriteFile(filepath.Join(dir, "package.json"),
			[]byte(`{"dependencies": {"express": "^4", "`+name+`": "^2.1"}}`), 0o600))
		rep, err := Detect(dir)
		require.NoError(t, err)

		rc, err := draftRailpack(rep, "p")

		require.NoError(t, err)
		require.Len(t, rc.Services, 1)
		assert.Equal(t, old, slices.Contains(rc.Services[0].Command, "--mysql-native-password=ON"), name)
	}
}
