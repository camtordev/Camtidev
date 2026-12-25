package introspect

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// HU-ANA-02: the columns that the running database lets nobody repeat are facts with their evidence.
func TestANA02_UniqueColumnsOfTheDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "schema.json")
	var res Result
	require.NoError(t, addTables(path, &res), "a run without data has no schema")
	assert.Empty(t, res.Facts)

	require.NoError(t, os.WriteFile(path, []byte(`{"tables":[{"name":"users","columns":[{"name":"id","key":"primary"},
{"name":"email","type":"varchar(9)","key":"unique"}]}]}`), 0o600))
	require.NoError(t, addTables(path, &res))
	var got []string
	for _, f := range res.Facts {
		require.Len(t, f.Evidence, 1)
		got = append(got, f.Subject+" "+f.Predicate)
	}
	assert.Equal(t, []string{"table:users.id field", "table:users.email field", "table:users.email rule:unique"}, got)
	assert.Len(t, res.Outputs, 1)
}
