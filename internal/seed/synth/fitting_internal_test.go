package synth

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// CA-DAT-03.1: the type of a column wins over a name that suggests something it cannot hold.
func TestDAT03_1_TheTypeWinsOverTheName(t *testing.T) {
	for _, c := range []struct{ name, kind, want string }{
		{"email_verified_at", "timestamp", "datetime"}, {"address_date", "date", "date"},
		{"password_client", "tinyint", "int"}, {"email_sent", "boolean", "bool"}, {"email", "varchar", "email"},
		{"total", "decimal", "amount"}, {"stock", "int", "quantity"}, {"zip", "int", "zip"},
	} {
		got, _ := kindOf(Column{Name: c.name, Type: c.kind})
		assert.Equal(t, c.want, got, c.name)
	}
}

// CA-DAT-03.1: to make a row different only its unique columns change, and never a date.
func TestDAT03_1_OnlyUniqueColumnsAreForced(t *testing.T) {
	table := &Table{Name: "tokens", PK: []string{"id"}, Uniques: [][]string{{"at"}, {"email", "kind"}}}
	assert.True(t, mustDiffer(table, Column{Name: "id", Type: "varchar"}))
	assert.True(t, mustDiffer(table, Column{Name: "kind", Type: "tinyint"}))
	assert.False(t, mustDiffer(table, Column{Name: "revoked", Type: "tinyint"}))
	assert.False(t, mustDiffer(table, Column{Name: "at", Type: "timestamp"}))
}

// CA-DAT-04.1: a table that declares no key is known by its column id (wareshouse-management-system).
func TestDAT04_1_TableWithoutKeyIsKnownByItsID(t *testing.T) {
	s := parseSchema("users\tid\tchar\tNO\t\t\t36\nusers\temail\tvarchar\tNO\t\t\t60\n"+
		"logs\ttext\tvarchar\tNO\t\t\t60\n", "", "", "")

	users, ok := s.Table("users")
	assert.True(t, ok)
	assert.Equal(t, []string{"id"}, users.PK)
	logs, _ := s.Table("logs")
	assert.Empty(t, logs.PK)
}
