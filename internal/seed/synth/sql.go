package synth

import (
	"fmt"
	"strconv"
	"strings"
)

type dialect struct{ engine string }

func (d dialect) ident(name string) string {
	if d.engine == EngineMySQL {
		return "`" + strings.ReplaceAll(name, "`", "``") + "`"
	}
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

// literal renders a value as a SQL literal; strings are quoted and escaped for the engine.
func (d dialect) literal(v any) string {
	switch x := v.(type) {
	case nil:
		return "NULL"
	case string:
		s := strings.ReplaceAll(x, "'", "''")
		if d.engine == EngineMySQL {
			s = strings.ReplaceAll(s, `\`, `\\`)
		}
		return "'" + s + "'"
	case bool:
		return d.boolean(x)
	case int:
		return strconv.Itoa(x)
	case int64:
		return strconv.FormatInt(x, 10)
	case float64:
		return strconv.FormatFloat(x, 'f', 2, 64)
	default:
		return d.literal(fmt.Sprint(x))
	}
}

// boolean renders TRUE and FALSE; SQLite before 3.23 has no such keywords, so it gets 1 and 0.
func (d dialect) boolean(b bool) string {
	switch {
	case d.engine == EngineSQLite && b:
		return "1"
	case d.engine == EngineSQLite:
		return "0"
	case b:
		return "TRUE"
	default:
		return "FALSE"
	}
}

// maxStatement bounds one INSERT so it fits in an argument of the database client.
const maxStatement = 60 << 10

// inserts builds the INSERT statements of rows (each row has one value per column), split by size.
func (d dialect) inserts(table string, cols []string, rows [][]any) []string {
	quoted := make([]string, len(cols))
	for i, c := range cols {
		quoted[i] = d.ident(c)
	}
	head := fmt.Sprintf("INSERT INTO %s (%s) VALUES ", d.ident(table), strings.Join(quoted, ", "))
	var out []string
	var sb strings.Builder
	for _, r := range rows {
		vals := make([]string, len(r))
		for i, v := range r {
			vals[i] = d.literal(v)
		}
		tuple := "(" + strings.Join(vals, ", ") + ")"
		if sb.Len() > 0 && sb.Len()+len(tuple) > maxStatement {
			out = append(out, sb.String())
			sb.Reset()
		}
		if sb.Len() == 0 {
			sb.WriteString(head)
		} else {
			sb.WriteString(", ")
		}
		sb.WriteString(tuple)
	}
	if sb.Len() > 0 {
		out = append(out, sb.String())
	}
	return out
}
