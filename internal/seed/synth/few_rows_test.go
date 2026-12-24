package synth_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/seed/synth"
)

// T-DAT-03.1: a table whose constraints leave fewer rows than asked gets the ones that fit and a warning. A single
// user, created by the seed command of microblog, admits one row of followers, and the whole run failed.
func TestDAT03_1_TableGetsTheRowsThatFit(t *testing.T) {
	db := openLiteWith(t, `CREATE TABLE person (id integer PRIMARY KEY, nick varchar(20) NOT NULL);
INSERT INTO person VALUES (1, 'ana');
CREATE TABLE followers (follower_id integer NOT NULL REFERENCES person (id),
  followed_id integer NOT NULL REFERENCES person (id), PRIMARY KEY (follower_id, followed_id));
CREATE TABLE post (id integer PRIMARY KEY AUTOINCREMENT, person_id integer NOT NULL REFERENCES person (id));`, "")
	ctx := context.Background()

	rep, err := synth.Run(ctx, synth.Config{Engine: synth.EngineSQLite, Runner: db, Seed: 2, Rows: 5})

	require.NoError(t, err)
	out, err := db.Query(ctx, "SELECT (SELECT count(*) FROM followers), (SELECT count(*) FROM post)")
	require.NoError(t, err)
	assert.Equal(t, "1\t5", strings.TrimSpace(out))
	require.Len(t, rep.Warnings, 1)
	assert.Contains(t, rep.Warnings[0], "followers has 1 of 5 rows")
}

// T-DAT-03.2: a char(32) or char(36) holds a UUID. Django reads any other text there as an error, and every page with
// that record answered HTTP 500 (django-locallibrary).
func TestDAT03_2_FixedLengthTextIsAUUID(t *testing.T) {
	db := openLiteWith(t, `CREATE TABLE copy (id char(32) NOT NULL PRIMARY KEY, ref char(36) NOT NULL,
  lang char(2) NOT NULL);`,
		"")
	ctx := context.Background()

	_, err := synth.Run(ctx, synth.Config{Engine: synth.EngineSQLite, Runner: db, Seed: 2, Rows: 5})

	require.NoError(t, err)
	out, err := db.Query(ctx, "SELECT id, ref, lang FROM copy")
	require.NoError(t, err)
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		assert.Regexp(t, `^[0-9a-f]{32}\t[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}\t.{1,2}$`, line)
	}
}

// T-DAT-03.2: a text column named as JSON holds JSON, since the application parses it (payload_json of microblog).
func TestDAT03_2_JSONTextIsJSON(t *testing.T) {
	db := openLiteWith(t, `CREATE TABLE notice (id integer PRIMARY KEY, payload_json text NOT NULL);`, "")
	ctx := context.Background()

	_, err := synth.Run(ctx, synth.Config{Engine: synth.EngineSQLite, Runner: db, Seed: 2, Rows: 3})

	require.NoError(t, err)
	out, err := db.Query(ctx, "SELECT payload_json FROM notice")
	require.NoError(t, err)
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		assert.True(t, json.Valid([]byte(line)), line)
	}
}
