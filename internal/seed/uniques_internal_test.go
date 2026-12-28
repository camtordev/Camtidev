package seed

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// schemaDB answers the query of the columns and the one of the unique indexes.
type schemaDB struct {
	columns, uniques string
	queries          int
}

func (s *schemaDB) Exec(_ context.Context, _ string, _ map[string]string, cmd ...string) (string, error) {
	s.queries++
	if strings.Contains(strings.Join(cmd, " "), "statistics") {
		return s.uniques, nil
	}
	return s.columns, nil
}

func (s *schemaDB) WebComponent() string { return "app" }
func (s *schemaDB) WebFramework() string { return "laravel" }

// Encargo 6: the unique indexes of two or more columns are kept with their table; the ones of one column are already
// in the key of the column.
func TestSchema_UniqueIndexesOfSeveralColumns(t *testing.T) {
	db := &schemaDB{
		columns: "tags\tid\tbigint\tNO\tPRI\ntags\tuser_id\tbigint\tNO\t\ntags\tname\tvarchar(50)\tNO\t\n" +
			"users\temail\tvarchar(90)\tNO\tUNI\n",
		uniques: "tags\ttags_user_id_name_unique\tuser_id\ntags\ttags_user_id_name_unique\tname\n" +
			"users\tusers_email_unique\temail\n",
	}

	s, err := introspect(context.Background(), db, Database{Service: "db", Engine: "mysql"})

	require.NoError(t, err)
	require.Len(t, s.Tables, 2)
	assert.Equal(t, [][]string{{"user_id", "name"}}, s.Tables[0].Uniques)
	assert.Empty(t, s.Tables[1].Uniques)
}

// Encargo 6: without a column that points to another record no value can be unique within one, and the indexes are
// not read.
func TestSchema_UniqueIndexesOnlyWithReferences(t *testing.T) {
	db := &schemaDB{columns: "users\tid\tbigint\tNO\tPRI\nusers\temail\tvarchar(90)\tNO\tUNI\n"}

	_, err := introspect(context.Background(), db, Database{Service: "db", Engine: "postgresql"})

	require.NoError(t, err)
	assert.Equal(t, 1, db.queries)
}
