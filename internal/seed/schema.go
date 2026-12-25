package seed

import (
	"context"
	"fmt"
	"strings"

	"github.com/camtordev/bunji/internal/execution/sandbox"
)

// Database is the database service of the sandbox, where the schema is read from.
type Database struct {
	// Service is the name of the compose service.
	Service string
	// Engine is mysql or postgresql.
	Engine string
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
	// Key is "primary" for a primary key column.
	Key string `json:"key,omitempty"`
}

// columnsQueryMySQL lists the columns of the sandbox database.
var columnsQueryMySQL = "SELECT table_name, column_name, column_type, is_nullable, column_key " +
	"FROM information_schema.columns WHERE table_schema = '" + sandbox.DBName + "' " +
	"ORDER BY table_name, ordinal_position"

// columnsQueryPostgres lists the columns of the public schema; the key column says whether it is a primary key.
const columnsQueryPostgres = "SELECT c.table_name, c.column_name, c.data_type, c.is_nullable, " +
	"CASE WHEN EXISTS (SELECT 1 FROM information_schema.table_constraints t " +
	"JOIN information_schema.key_column_usage k ON k.constraint_name = t.constraint_name " +
	"AND k.table_schema = t.table_schema AND k.table_name = t.table_name " +
	"WHERE t.constraint_type = 'PRIMARY KEY' AND k.table_schema = c.table_schema " +
	"AND k.table_name = c.table_name AND k.column_name = c.column_name) THEN 'PRI' ELSE '' END " +
	"FROM information_schema.columns c WHERE c.table_schema = 'public' ORDER BY c.table_name, c.ordinal_position"

// introspect reads the tables and columns of the sandbox database from its own container.
func introspect(ctx context.Context, sys System, db Database) (Schema, error) {
	var cmd []string
	var env map[string]string
	switch db.Engine {
	case sandbox.EngineMySQL:
		cmd = []string{"mysql", sandbox.MySQLCharset, "-N", "-B", "-u" + sandbox.DBUser, sandbox.DBName,
			"-e", columnsQueryMySQL}
		env = mysqlPassword()
	case sandbox.EnginePostgres:
		cmd = []string{"psql", "-U", sandbox.DBUser, "-d", sandbox.DBName, "-At", "-F", "\t", "-c",
			columnsQueryPostgres}
		env = map[string]string{"PGPASSWORD": sandbox.DBPassword}
	default:
		return Schema{}, fmt.Errorf("seed: no introspection for engine %q", db.Engine)
	}
	out, err := sys.Exec(ctx, db.Service, env, cmd...)
	if err != nil {
		return Schema{}, fmt.Errorf("seed: read the schema: %w: %s", err, lastLine(out, nil))
	}
	return parseSchema(out), nil
}

// mysqlPassword gives the client its password without the command line: there it writes a warning, which arrives in the
// middle of the rows and gave a table named "mysql: admin".
func mysqlPassword() map[string]string { return map[string]string{"MYSQL_PWD": sandbox.DBPassword} }

// parseSchema reads rows "table<TAB>column<TAB>type<TAB>YES|NO<TAB>PRI|..." into tables.
func parseSchema(out string) Schema {
	s := Schema{Tables: []Table{}}
	for _, line := range strings.Split(out, "\n") {
		f := strings.Split(strings.TrimRight(line, "\r"), "\t")
		if len(f) < 5 {
			continue
		}
		col := Column{Name: f[1], Type: f[2], Nullable: strings.EqualFold(f[3], "YES")}
		if f[4] == "PRI" {
			col.Key = "primary"
		}
		if n := len(s.Tables); n > 0 && s.Tables[n-1].Name == f[0] {
			s.Tables[n-1].Columns = append(s.Tables[n-1].Columns, col)
			continue
		}
		s.Tables = append(s.Tables, Table{Name: f[0], Columns: []Column{col}})
	}
	return s
}
