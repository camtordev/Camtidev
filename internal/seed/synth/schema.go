package synth

import (
	"context"
	"fmt"
	"strings"
)

// Engines supported by the generator.
const (
	EnginePostgres = "postgresql"
	EngineMySQL    = "mysql"
	EngineSQLite   = "sqlite"
)

// Runner executes SQL with the client of the database container and returns its tab separated output (no headers).
type Runner interface {
	Query(ctx context.Context, sql string) (string, error)
}

// Schema is the part of the catalog of the database the generator needs.
type Schema struct {
	Tables []Table
}

// Table is a table with its constraints.
type Table struct {
	Name    string
	Columns []Column
	// PK lists the columns of the primary key.
	PK  []string
	FKs []FK
	// Uniques lists the groups of columns that must be unique, besides the primary key.
	Uniques [][]string
}

// Column is a column and what its constraints allow.
type Column struct {
	Name     string
	Type     string
	Nullable bool
	// Auto is true for columns the database fills (serial, identity, auto_increment).
	Auto bool
	// Len is the maximum length of a text column; 0 when unlimited.
	Len int
	// Enum are the values that a check constraint or a type that is a list allows; nil when unconstrained.
	Enum []string
	// Min is the lower bound a check constraint gives; nil when unconstrained.
	Min *float64
	// Max is the upper bound a check constraint gives; nil when unconstrained.
	Max *float64
	// Under is the bound that the digits of a decimal column give: decimal(3,1) holds numbers under 100. 0 is none.
	Under float64
}

// FK is a foreign key of one column.
type FK struct {
	Column, RefTable, RefColumn string
}

// Table returns the table called name.
func (s Schema) Table(name string) (*Table, bool) {
	for i := range s.Tables {
		if s.Tables[i].Name == name {
			return &s.Tables[i], true
		}
	}
	return nil, false
}

// Column returns the column called name.
func (t *Table) Column(name string) (*Column, bool) {
	for i := range t.Columns {
		if t.Columns[i].Name == name {
			return &t.Columns[i], true
		}
	}
	return nil, false
}

// noChecks is what a MySQL without check constraints says about their table.
const noChecks = "Unknown table 'check_constraints'"

// Introspect reads the schema of the sandbox database (database name db, used only by MySQL; SQLite reads the file
// the Runner opens).
func Introspect(ctx context.Context, r Runner, engine, db string) (Schema, error) {
	q, err := queriesFor(engine, db)
	if err != nil {
		return Schema{}, err
	}
	var out [4]string
	for i, sql := range []string{q.columns, q.fks, q.uniques, q.checks} {
		if out[i], err = r.Query(ctx, sql); err != nil && sql == q.checks && strings.Contains(err.Error(), noChecks) {
			out[i] = "" // MySQL before 8.0.16 reads the checks and drops them
		} else if err != nil {
			return Schema{}, fmt.Errorf("synth: introspect: %w", err)
		}
	}
	if q.checksOf != nil {
		out[3] = q.checksOf(out[3])
	}
	return parseSchema(out[0], out[1], out[2], out[3]), nil
}

func rows(out string) [][]string {
	var res [][]string
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimRight(line, "\r")
		if line != "" {
			res = append(res, strings.Split(line, "\t"))
		}
	}
	return res
}
