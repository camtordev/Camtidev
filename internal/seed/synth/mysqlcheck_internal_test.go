package synth

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// CA-DAT-03.2: MySQL gives the texts of a check with their quotes escaped, and the values are the ones inside
// (cbt-flask).
func TestDAT03_2_CheckAsMySQLGivesIt(t *testing.T) {
	table := Table{Columns: []Column{{Name: "jawaban", Type: "char", Len: 1}}}
	applyCheck(&table, "(`jawaban` in (_utf8mb4\\\\'A\\\\',_utf8mb4\\\\'B\\\\'))")
	assert.Equal(t, []string{"A", "B"}, table.Columns[0].Enum)
}
