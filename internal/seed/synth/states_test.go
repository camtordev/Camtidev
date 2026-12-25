package synth_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/seed/synth"
)

// CA-DAT-03.1: a state kept as a text gets the words of its own records, and the most used one more often; a table that
// the code never names gets the ones of any, and a type without an owner stays a word like any other. With a state that
// no page knows, the customer of Martoquinz_Bank_web had accounts that no form listed.
func TestDAT03_1_RecordsInAStateThatTheCodeKnows(t *testing.T) {
	db := openLiteWith(t, `CREATE TABLE bank_accounts (id integer PRIMARY KEY AUTOINCREMENT,
  status varchar(20) NOT NULL);
CREATE TABLE shop_order (id integer PRIMARY KEY AUTOINCREMENT, status varchar(20) NOT NULL);
CREATE TABLE tickets (id integer PRIMARY KEY AUTOINCREMENT, status varchar(6) NOT NULL, type varchar(20) NOT NULL);`,
		"?_pragma=foreign_keys(1)")
	cfg := synth.Config{Engine: synth.EngineSQLite, Runner: db, Seed: 3, Rows: 40, Lang: "en", States: []synth.State{
		{Of: "BankAccount", Column: "status", Value: "ACTIVE"}, {Of: "account", Column: "status", Value: "CLOSED"},
		{Of: "Order", Column: "status", Value: "paid"}, {Of: "file", Column: "type", Value: "image"}}}

	_, err := synth.Run(context.Background(), cfg)

	require.NoError(t, err)
	values := func(sql string) []string { return column(t, db, sql) }
	assert.Equal(t, []string{"ACTIVE", "CLOSED"},
		values("SELECT status FROM bank_accounts GROUP BY status ORDER BY count(*) DESC, status"))
	assert.Equal(t, []string{"paid"}, values("SELECT DISTINCT status FROM shop_order"))
	assert.Subset(t, []string{"ACTIVE", "CLOSED", "paid"}, values("SELECT DISTINCT status FROM tickets"))
	assert.NotContains(t, values("SELECT DISTINCT type FROM tickets"), "image")
}
