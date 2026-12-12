package synth

import (
	"regexp"
	"strconv"
	"strings"
)

func parseSchema(columns, fks, uniques, checks string) Schema {
	var s Schema
	index := map[string]int{}
	table := func(name string) *Table {
		i, ok := index[name]
		if !ok {
			i = len(s.Tables)
			index[name] = i
			s.Tables = append(s.Tables, Table{Name: name})
		}
		return &s.Tables[i]
	}
	for _, f := range rows(columns) {
		if len(f) < 7 {
			continue
		}
		t := table(f[0])
		n, _ := strconv.Atoi(f[6])
		t.Columns = append(t.Columns, Column{Name: f[1], Type: strings.ToLower(f[2]),
			Nullable: strings.EqualFold(f[3], "YES"), Auto: f[5] == "auto", Len: n})
		if f[4] == "PRI" {
			t.PK = append(t.PK, f[1])
		}
	}
	for _, f := range rows(fks) {
		if len(f) >= 4 {
			t := table(f[0])
			t.FKs = append(t.FKs, FK{Column: f[1], RefTable: f[2], RefColumn: f[3]})
		}
	}
	parseUniques(rows(uniques), table)
	for _, f := range rows(checks) {
		if len(f) >= 2 {
			applyCheck(table(strings.Trim(f[0], `"`)), strings.Join(f[1:], " "))
		}
	}
	return s
}

func parseUniques(rs [][]string, table func(string) *Table) {
	lastTable, lastName := "", ""
	for _, f := range rs {
		if len(f) < 3 {
			continue
		}
		t := table(f[0])
		if f[0] == lastTable && f[1] == lastName {
			t.Uniques[len(t.Uniques)-1] = append(t.Uniques[len(t.Uniques)-1], f[2])
			continue
		}
		t.Uniques = append(t.Uniques, []string{f[2]})
		lastTable, lastName = f[0], f[1]
	}
}

var (
	enumRe  = regexp.MustCompile("(?is)[(`\"]*([a-z_][a-z0-9_]*)[`\"]*\\)?(?:::[a-z ]+)?\\)?\\s*(?:=\\s*ANY|IN)\\b(.*)")
	valueRe = regexp.MustCompile(`'((?:[^']|'')*)'`)
	minRe   = regexp.MustCompile("(?i)[(`\"]*([a-z_][a-z0-9_]*)[`\"]*\\)?\\s*>=?\\s*\\(?(-?\\d+(?:\\.\\d+)?)")
)

// applyCheck understands the two checks that decide which values are valid: a list of allowed values and a lower
// bound. Any other check is left to the database, which rejects a row that breaks it.
func applyCheck(t *Table, clause string) {
	if m := enumRe.FindStringSubmatch(clause); m != nil {
		if c, ok := t.Column(m[1]); ok {
			for _, v := range valueRe.FindAllStringSubmatch(m[2], -1) {
				c.Enum = append(c.Enum, strings.ReplaceAll(v[1], "''", "'"))
			}
		}
		return
	}
	if m := minRe.FindStringSubmatch(clause); m != nil {
		if c, ok := t.Column(m[1]); ok {
			v, _ := strconv.ParseFloat(m[2], 64)
			if strings.Contains(clause, ">=") {
				c.Min = &v
			} else {
				w := v + 1
				c.Min = &w
			}
		}
	}
}
