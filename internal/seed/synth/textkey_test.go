package synth_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/seed/synth"
)

// CA-DAT-03.1: a key of text is one that an application makes up and not a word (PhoneCareHub); a key that somebody
// chooses, such as a code, is still a word.
func TestDAT03_1_KeysOfText(t *testing.T) {
	db := openLiteWith(t, `CREATE TABLE services (id TEXT PRIMARY KEY, title VARCHAR(40) NOT NULL);
CREATE TABLE reviews (id VARCHAR(25) PRIMARY KEY, service_id TEXT NOT NULL REFERENCES services(id));
CREATE TABLE coins (code VARCHAR(30) PRIMARY KEY, title VARCHAR(40) NOT NULL);`, "")
	ctx := context.Background()

	_, err := synth.Run(ctx, synth.Config{Engine: synth.EngineSQLite, Runner: db, Seed: 3, Rows: 5})

	require.NoError(t, err)
	for _, id := range column(t, db, "SELECT id FROM services") {
		assert.Regexp(t, `^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`, id)
	}
	for _, id := range column(t, db, "SELECT id FROM reviews") {
		assert.Regexp(t, `^[0-9a-f-]{25}$`, id)
	}
	assert.NotRegexp(t, `^[0-9a-f]{8}-`, column(t, db, "SELECT code FROM coins")[0])
	assert.Equal(t, []string{"5"},
		column(t, db, "SELECT count(*) FROM reviews WHERE service_id IN (SELECT id FROM services)"))
}
