package synth_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/seed/synth"
)

// CA-DAT-03.1: the tables of the Rails engines stay empty. A fake attachment points to a file that does not exist, so
// the profile of the Rails tutorial app failed for its microposts.
func TestDAT03_1_RailsEngineTablesStayEmpty(t *testing.T) {
	db := openLiteWith(t, `CREATE TABLE microposts (id integer PRIMARY KEY AUTOINCREMENT, content text NOT NULL);
CREATE TABLE active_storage_attachments (id integer PRIMARY KEY AUTOINCREMENT, name varchar NOT NULL,
  record_type varchar NOT NULL, record_id integer NOT NULL);`, "")

	rep, err := synth.Run(context.Background(), synth.Config{Engine: synth.EngineSQLite, Runner: db, Seed: 2, Rows: 5})

	require.NoError(t, err)
	assert.ElementsMatch(t, []synth.TableReport{{Name: "microposts", Rows: 5},
		{Name: "active_storage_attachments", Skipped: true, Reason: synth.ReasonFramework}}, rep.Tables)
}
