package seed

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/camtordev/bunji/internal/seed/synth"
)

// CA-DAT-01.1: the length of a column is a limit only where the database refuses a longer value: SQLite keeps it whole.
func TestSchemaOf_LengthsThatAreDemanded(t *testing.T) {
	read := synth.Schema{Tables: []synth.Table{{Name: "users", Columns: []synth.Column{{Name: "email", Len: 120}}}}}

	assert.Equal(t, 120, schemaOf(read, synth.EngineMySQL).Tables[0].Columns[0].MaxLength)
	assert.Zero(t, schemaOf(read, synth.EngineSQLite).Tables[0].Columns[0].MaxLength)
}
