package introspect

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/camtordev/bunji/internal/model"
	"github.com/camtordev/bunji/internal/pipeline"
)

// kindTable marks the columns of the database of the system.
const kindTable = "table"

// schemaArtifact is the schema that the data stage read from the running database. That stage uses this package, so its
// names are written here.
var schemaArtifact = pipeline.ArtifactRef{Stage: "seed", Name: "schema.json"}

// column is a column of the schema, with what the database demands of its values.
type column struct {
	Name, Key, References string
	MaxLength             int
	Values                []string
	Min, Max              *float64
}

// columnRules returns what the database demands of the values of its columns, as rules of its tables: many
// applications leave those checks to it, and no code says them (Anime-WebSite). A run without data has no schema.
func columnRules(path string) ([]Field, error) {
	var schema struct {
		Tables []struct {
			Name    string
			Columns []column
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
			f.Rules = append(f.Rules, c.limits()...)
			fields = append(fields, f)
		}
	}
	return fields, nil
}

// defaultLengths are the ones that a framework gives to a text when nobody chooses one.
var defaultLengths = []int{191, 255, 256}

// longest is the length from which a limit is the one of the type of the column.
const longest = 10000

// limits returns the rules of a column besides the unique one. The list of a flag is no rule: its values are the two
// of a box.
func (c column) limits() []FieldRule {
	var out []FieldRule
	add := func(kind model.RuleKind, params ...string) {
		out = append(out, FieldRule{Kind: string(kind), Params: params})
	}
	if table, key, ok := strings.Cut(c.References, "."); ok {
		add(model.RuleExists, table, key)
	}
	if c.MaxLength > 0 && c.MaxLength < longest && !slices.Contains(defaultLengths, c.MaxLength) {
		add(model.RuleMaxLength, strconv.Itoa(c.MaxLength))
	}
	if len(c.Values) > 2 || len(c.Values) == 2 && !flag.MatchString(strings.Join(c.Values, ",")) {
		add(model.RuleEnum, c.Values...)
	}
	for kind, v := range map[model.RuleKind]*float64{model.RuleMin: c.Min, model.RuleMax: c.Max} {
		if v != nil {
			add(kind, strconv.FormatFloat(*v, 'f', -1, 64))
		}
	}
	slices.SortFunc(out, func(a, b FieldRule) int { return strings.Compare(a.Kind, b.Kind) })
	return out
}

// flag matches the two values of a yes or no.
var flag = regexp.MustCompile(`(?i)^(?:0,1|1,0|true,false|false,true|y,n|n,y|yes,no|no,yes)$`)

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
	fields, err := columnRules(path)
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
