package seed

import (
	"context"
	"slices"

	"github.com/camtordev/bunji/internal/seed/synth"
)

// readLimits completes the schema with what the database demands of each column: whatever the language of the
// application is, a value that its database refuses is not valid. It reads the tables as they are at the end, since
// some frameworks make them without migrations, when the application starts.
func (p *Preparer) readLimits(ctx context.Context, in Input, rep *Report) {
	cfg, ok := filledDatabase(ctx, in, rep)
	if !ok {
		return
	}
	read, err := synth.Introspect(ctx, cfg.Runner, cfg.Engine, cfg.Database)
	if err != nil {
		p.deps.Logger.WarnContext(ctx, "limits of the columns not read", "error", err)
		return
	}
	full := schemaOf(read, cfg.Engine)
	if rep.Schema == nil {
		rep.Schema = full
		return
	}
	for _, t := range full.Tables {
		i := slices.IndexFunc(rep.Schema.Tables, func(o Table) bool { return o.Name == t.Name })
		if i < 0 {
			rep.Schema.Tables = append(rep.Schema.Tables, t)
			continue
		}
		rep.Schema.Tables[i].limit(t)
	}
}

// limit takes the limits of the columns of the same table as another reading has them.
func (t *Table) limit(from Table) {
	for i, c := range t.Columns {
		j := slices.IndexFunc(from.Columns, func(o Column) bool { return o.Name == c.Name })
		if j < 0 {
			continue
		}
		o := from.Columns[j]
		o.Type, o.Nullable, o.Key = c.Type, c.Nullable, c.Key
		t.Columns[i] = o
	}
}

// lengthIn returns the longest text that a column takes, or 0. SQLite takes any, whatever the column says.
func lengthIn(engine string, c synth.Column) int {
	if engine == synth.EngineSQLite {
		return 0
	}
	return c.Len
}

// schemaOf turns the schema of the generator into the one of the report.
func schemaOf(read synth.Schema, engine string) *Schema {
	s := &Schema{Tables: []Table{}}
	for _, t := range read.Tables {
		out := Table{Name: t.Name}
		for _, c := range t.Columns {
			col := Column{Name: c.Name, Type: c.Type, Nullable: c.Nullable,
				MaxLength: lengthIn(engine, c), Values: c.Enum, Min: c.Min, Max: c.Max}
			switch only := []string{c.Name}; {
			case slices.Contains(t.PK, c.Name):
				col.Key = keyPrimary
			case slices.ContainsFunc(t.Uniques, func(group []string) bool { return slices.Equal(group, only) }):
				col.Key = keyUnique
			}
			for _, fk := range t.FKs {
				if fk.Column == c.Name && fk.RefColumn != "" {
					col.References = fk.RefTable + "." + fk.RefColumn
				}
			}
			out.Columns = append(out.Columns, col)
		}
		for _, group := range t.Uniques {
			if len(group) > 1 {
				out.Uniques = append(out.Uniques, group)
			}
		}
		s.Tables = append(s.Tables, out)
	}
	return s
}
