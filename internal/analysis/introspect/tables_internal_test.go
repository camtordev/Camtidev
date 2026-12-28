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

// Encargo 6: a value that is unique only within another record says within which; an index where it is not clear
// which column is the value says nothing.
func TestANA02_UniqueWithinAnotherRecord(t *testing.T) {
	cases := map[string]struct {
		uniques [][]string
		column  string
		want    []string
	}{
		"per user": {[][]string{{"user_id", "name"}}, "name", []string{"within:user_id"}},
		"per company and team": {[][]string{{"companyId", "team_id", "code"}}, "code",
			[]string{"within:companyId", "within:team_id"}},
		"the reference":   {[][]string{{"user_id", "name"}}, "user_id", nil},
		"two values":      {[][]string{{"name", "slug"}}, "name", nil},
		"two references":  {[][]string{{"user_id", "project_id"}}, "project_id", nil},
		"not in an index": {[][]string{{"user_id", "name"}}, "title", nil},
	}
	for name, c := range cases {
		assert.Equal(t, c.want, scopeOf(c.column, c.uniques), name)
	}

	path := filepath.Join(t.TempDir(), "schema.json")
	require.NoError(t, os.WriteFile(path, []byte(`{"tables":[{"name":"tags","columns":[{"name":"id","key":"primary"},
{"name":"user_id"},{"name":"name"}],"uniques":[["user_id","name"]]}]}`), 0o600))
	var res Result
	require.NoError(t, addTables(path, &res))
	got := map[string]string{}
	for _, f := range res.Facts {
		got[f.Subject+" "+f.Predicate] = f.Value
	}
	assert.Equal(t, "within:user_id", got["table:tags.name rule:unique"])
	assert.NotContains(t, got, "table:tags.user_id rule:unique")
}
