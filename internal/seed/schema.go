package seed

import (
	"context"
	"fmt"
	"regexp"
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
	// Uniques are the unique indexes of two or more columns, without a condition: a value is unique only together
	// with the others, as a name per user.
	Uniques [][]string `json:"uniques,omitempty"`
}

// Column is a column of a table.
type Column struct {
	Name     string `json:"name"`
	Type     string `json:"type"`
	Nullable bool   `json:"nullable"`
	// Key is "primary" for a primary key column, and "unique" for one that no other row can repeat.
	Key string `json:"key,omitempty"`
	// References is "<table>.<column>" for a column that must have a value of another table.
	References string `json:"references,omitempty"`
	// MaxLength is the length of a text column with a limit.
	MaxLength int `json:"maxLength,omitempty"`
	// Values are the only ones that a check or the type of the column allows.
	Values []string `json:"values,omitempty"`
	// Min and Max are the bounds that a check gives.
	Min *float64 `json:"min,omitempty"`
	Max *float64 `json:"max,omitempty"`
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

// uniquesQueryMySQL lists the columns of the unique indexes, in their order. MySQL keeps no condition on an index.
const uniquesQueryMySQL = "SELECT table_name, index_name, column_name FROM information_schema.statistics " +
	"WHERE table_schema = DATABASE() AND non_unique = 0 AND index_name <> 'PRIMARY' " +
	"ORDER BY table_name, index_name, seq_in_index"

// uniquesQueryPostgres lists the columns of the unique indexes of several columns without a condition, in their order.
const uniquesQueryPostgres = "SELECT t.relname, i.relname, a.attname FROM pg_index x " +
	"JOIN pg_class t ON t.oid = x.indrelid JOIN pg_class i ON i.oid = x.indexrelid " +
	"JOIN pg_namespace n ON n.oid = t.relnamespace " +
	"JOIN LATERAL unnest(x.indkey) WITH ORDINALITY AS k(attnum, ord) ON true " +
	"JOIN pg_attribute a ON a.attrelid = t.oid AND a.attnum = k.attnum " +
	"WHERE n.nspname = 'public' AND x.indisunique AND NOT x.indisprimary AND x.indpred IS NULL " +
	"AND x.indnatts > 1 ORDER BY t.relname, i.relname, k.ord"

// introspect reads the tables and columns of the sandbox database from its own container, and its unique indexes of
// several columns; without these the schema is still read.
func introspect(ctx context.Context, sys System, db Database) (Schema, error) {
	query, uniques := columnsQueryMySQL, uniquesQueryMySQL
	switch db.Engine {
	case sandbox.EngineMySQL:
	case sandbox.EnginePostgres:
		query, uniques = columnsQueryPostgres, uniquesQueryPostgres
	default:
		return Schema{}, fmt.Errorf("seed: no introspection for engine %q", db.Engine)
	}
	cmd, env := db.client(query)
	out, err := sys.Exec(ctx, db.Service, env, cmd...)
	if err != nil {
		return Schema{}, fmt.Errorf("seed: read the schema: %w: %s", err, lastLine(out, nil))
	}
	s := parseSchema(out)
	if !hasReference(s) {
		return s, nil // a value is unique within another record only when a column points to one
	}
	cmd, env = db.client(uniques)
	if out, err := sys.Exec(ctx, db.Service, env, cmd...); err == nil {
		addUniques(&s, out)
	}
	return s, nil
}

// referenceColumn matches a column that points to another record, as user_id.
var referenceColumn = regexp.MustCompile(`(?i)(?:_id|_uuid|[a-z]Id)$`)

func hasReference(s Schema) bool {
	for _, t := range s.Tables {
		for _, c := range t.Columns {
			if c.Key != keyPrimary && referenceColumn.MatchString(c.Name) {
				return true
			}
		}
	}
	return false
}

// addUniques reads rows "table<TAB>index<TAB>column" and keeps, in each table, the indexes of two or more columns.
func addUniques(s *Schema, out string) {
	type key struct{ table, index string }
	var order []key
	columns := map[key][]string{}
	for _, line := range strings.Split(out, "\n") {
		f := strings.Split(strings.TrimRight(line, "\r"), "\t")
		if len(f) != 3 {
			continue
		}
		k := key{f[0], f[1]}
		if _, ok := columns[k]; !ok {
			order = append(order, k)
		}
		columns[k] = append(columns[k], f[2])
	}
	for _, k := range order {
		for i := range s.Tables {
			if s.Tables[i].Name == k.table && len(columns[k]) > 1 {
				s.Tables[i].Uniques = append(s.Tables[i].Uniques, columns[k])
			}
		}
	}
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
