package introspect

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"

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
			}
			fields = append(fields, f)
		}
	}
	return fields, nil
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
