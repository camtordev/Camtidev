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

// CA-DAT-03.1: a column whose type the code declares only takes those values, whatever its name, and the words written
// near another field with its name do not count.
func TestDAT03_1_DeclaredTypeOfAColumn(t *testing.T) {
	db := openLiteWith(t, `CREATE TABLE sales (id integer PRIMARY KEY AUTOINCREMENT, status varchar(20) NOT NULL,
  payment_method varchar(20) NOT NULL, type varchar(20) NOT NULL);`, "?_pragma=foreign_keys(1)")
	cfg := synth.Config{Engine: synth.EngineSQLite, Runner: db, Seed: 3, Rows: 40, Lang: "en", States: []synth.State{
		{Column: "status", Value: "success"}, {Of: "sale", Column: "status", Value: "other"},
		{Of: "Sale", Column: "status", Value: "paid", Declared: true},
		{Of: "Sale", Column: "paymentMethod", Value: "cash", Declared: true},
		{Of: "Sale", Column: "type", Value: "retail", Declared: true},
		{Of: "Purchase", Column: "payment_method", Value: "check", Declared: true}}}

	_, err := synth.Run(context.Background(), cfg)

	require.NoError(t, err)
	assert.Equal(t, []string{"paid"}, column(t, db, "SELECT DISTINCT status FROM sales"))
	assert.Equal(t, []string{"cash"}, column(t, db, "SELECT DISTINCT payment_method FROM sales"))
	assert.Equal(t, []string{"retail"}, column(t, db, "SELECT DISTINCT type FROM sales"), "as the type of a user is")
}
