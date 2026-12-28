package introspect

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"regexp"
	"slices"

	"github.com/camtordev/bunji/internal/model"
	"github.com/camtordev/bunji/internal/pipeline"
)

// kindTable marks the columns of the database of the system.
const kindTable = "table"

// schemaArtifact is the schema that the data stage read from the running database. That stage uses this package, so its
// names are written here.
var schemaArtifact = pipeline.ArtifactRef{Stage: "seed", Name: "schema.json"}

// uniqueColumns returns the columns whose values the database lets nobody repeat, as rules of its tables: many
// applications leave that check to it, and no code says it (Anime-WebSite). A run without data has no schema.
func uniqueColumns(path string) ([]Field, error) {
	var schema struct {
		Tables []struct {
			Name    string
			Columns []struct{ Name, Key string }
			Uniques [][]string
		}
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err == nil {
		err = json.Unmarshal(data, &schema)
	}
	if err != nil {
		return nil, fmt.Errorf("introspect: read the schema: %w", err)
	}
	var fields []Field
	for _, t := range schema.Tables {
		for _, c := range t.Columns {
			f := Field{Scope: t.Name, Kind: kindTable, Name: c.Name}
			if c.Key == "unique" {
				f.Rules = []FieldRule{{Kind: string(model.RuleUnique)}}
			} else if within := scopeOf(c.Name, t.Uniques); within != nil {
				f.Rules = []FieldRule{{Kind: string(model.RuleUnique), Params: within}}
			}
			fields = append(fields, f)
		}
	}
	return fields, nil
}

// referenceColumn matches a column that points to another record, as user_id: what a value is unique within.
var referenceColumn = regexp.MustCompile(`(?i)(?:_id|_uuid|[a-z]Id)$`)

// scopeOf returns, as "within:<column>" params, the columns within which the value of column is unique: in an index
// with it, all the others point to another record and it does not. In any other index nothing is said, since it is
// not clear which column the value is (E-20, encargo 6).
func scopeOf(column string, uniques [][]string) []string {
	if referenceColumn.MatchString(column) {
		return nil
	}
	for _, index := range uniques {
		if !slices.Contains(index, column) {
			continue
		}
		var within []string
		for _, other := range index {
			if other != column {
				within = append(within, "within:"+other)
			}
		}
		if len(within) == len(index)-1 && !slices.ContainsFunc(index, func(other string) bool {
			return other != column && !referenceColumn.MatchString(other)
		}) {
			return within
		}
	}
	return nil
}

// addTables adds the columns of the database to the result.
func addTables(path string, res *Result) error {
	fields, err := uniqueColumns(path)
	if err != nil || len(fields) == 0 {
		return err
	}
	out, err := fieldsOutput("database", fields)
	if err != nil {
		return err
	}
	res.Outputs = append(res.Outputs, out)
	res.Facts = append(res.Facts, fieldFacts(fields, out)...)
	return nil
}
