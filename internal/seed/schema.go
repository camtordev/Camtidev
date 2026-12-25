package seed

import (
	"context"
	"fmt"
	"strings"

	"github.com/camtordev/bunji/internal/execution/sandbox"
)

// Database is the database service of the system, where the schema is read from.
type Database struct {
	// Service is the name of the compose service.
	Service string
	// Engine is mysql or postgresql.
	Engine string
	// Name, User and Password are the ones of a service of the project (database.go); empty for the one of the sandbox.
	Name, User, Password string
}

// Schema is the schema of the sandbox database after the migrations (seed/schema.json).
type Schema struct {
	Tables []Table `json:"tables"`
}

// Table is a table and its columns, in the order of the database.
type Table struct {
	Name    string   `json:"name"`
	Columns []Column `json:"columns"`
}

// Column is a column of a table.
type Column struct {
	Name     string `json:"name"`
	Type     string `json:"type"`
	Nullable bool   `json:"nullable"`
	// Key is "primary" for a primary key column, and "unique" for one that no other row can repeat.
	Key string `json:"key,omitempty"`
}

// columnsQueryMySQL lists the columns of the database in use.
const columnsQueryMySQL = "SELECT table_name, column_name, column_type, is_nullable, column_key " +
	"FROM information_schema.columns WHERE table_schema = DATABASE() ORDER BY table_name, ordinal_position"

// Keys of a column.
const (
	keyPrimary = "primary"
	keyUnique  = "unique"
)

// columnsQueryPostgres lists the columns of the public schema; the key column says whether it is a primary key or the
// only column of a unique index, as MySQL does.
const columnsQueryPostgres = "SELECT c.table_name, c.column_name, c.data_type, c.is_nullable, " +
	"CASE WHEN EXISTS (SELECT 1 FROM information_schema.table_constraints t " +
	"JOIN information_schema.key_column_usage k ON k.constraint_name = t.constraint_name " +
	"AND k.table_schema = t.table_schema AND k.table_name = t.table_name " +
	"WHERE t.constraint_type = 'PRIMARY KEY' AND k.table_schema = c.table_schema " +
	"AND k.table_name = c.table_name AND k.column_name = c.column_name) THEN 'PRI' " +
	"WHEN EXISTS (SELECT 1 FROM pg_index i JOIN pg_attribute a ON a.attrelid = i.indrelid AND a.attnum = i.indkey[0] " +
	"WHERE i.indrelid = (quote_ident(c.table_schema) || '.' || quote_ident(c.table_name))::regclass " +
	"AND i.indisunique AND i.indnatts = 1 AND i.indpred IS NULL " +
	"AND a.attname = c.column_name) THEN 'UNI' ELSE '' END " +
	"FROM information_schema.columns c WHERE c.table_schema = 'public' ORDER BY c.table_name, c.ordinal_position"

// introspect reads the tables and columns of the sandbox database from its own container.
func introspect(ctx context.Context, sys System, db Database) (Schema, error) {
	query := columnsQueryMySQL
	switch db.Engine {
	case sandbox.EngineMySQL:
	case sandbox.EnginePostgres:
		query = columnsQueryPostgres
	default:
		return Schema{}, fmt.Errorf("seed: no introspection for engine %q", db.Engine)
	}
	cmd, env := db.client(query)
	out, err := sys.Exec(ctx, db.Service, env, cmd...)
	if err != nil {
		return Schema{}, fmt.Errorf("seed: read the schema: %w: %s", err, lastLine(out, nil))
	}
	return parseSchema(out), nil
}

// parseSchema reads rows "table<TAB>column<TAB>type<TAB>YES|NO<TAB>PRI|..." into tables.
func parseSchema(out string) Schema {
	s := Schema{Tables: []Table{}}
	for _, line := range strings.Split(out, "\n") {
		f := strings.Split(strings.TrimRight(line, "\r"), "\t")
		if len(f) < 5 {
			continue
		}
		col := Column{Name: f[1], Type: f[2], Nullable: strings.EqualFold(f[3], "YES")}
		switch f[4] {
		case "PRI":
			col.Key = keyPrimary
		case "UNI":
			col.Key = keyUnique
		}
		if n := len(s.Tables); n > 0 && s.Tables[n-1].Name == f[0] {
			s.Tables[n-1].Columns = append(s.Tables[n-1].Columns, col)
			continue
		}
		s.Tables = append(s.Tables, Table{Name: f[0], Columns: []Column{col}})
	}
	return s
}
