package synth

import (
	"math"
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
			Nullable: strings.EqualFold(f[3], "YES"), Auto: f[5] == "auto", Len: n,
			Under: boundOf(f), Enum: listOf(f)})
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
	keyless(&s)
	resolveRefs(&s)
	return s
}

// listOf reads the values of a column whose type is a list of them.
func listOf(f []string) []string {
	if len(f) < 9 || f[8] == "" {
		return nil
	}
	return checkValues(strings.Join(f[8:], " "))
}

// boundOf reads how many digits a decimal column has before its point.
func boundOf(f []string) float64 {
	if len(f) < 8 {
		return 0
	}
	digits, err := strconv.Atoi(f[7])
	if err != nil || digits < 0 {
		return 0
	}
	return math.Pow10(digits)
}

// resolveRefs completes the foreign keys that name only the parent table (SQLite: REFERENCES parent), which point
// to its primary key, and follows the ones left on a renamed table: Django before 2.1.5 on SQLite 3.26 or later
// leaves keys on "<table>__old", a table that no longer exists, while the application keeps using <table>.
func resolveRefs(s *Schema) {
	for ti := range s.Tables {
		for fi := range s.Tables[ti].FKs {
			fk := &s.Tables[ti].FKs[fi]
			if base, renamed := strings.CutSuffix(fk.RefTable, "__old"); renamed {
				if _, gone := s.Table(fk.RefTable); !gone {
					if _, ok := s.Table(base); ok {
						fk.RefTable = base
					}
				}
			}
			if p, ok := s.Table(fk.RefTable); ok && fk.RefColumn == "" && len(p.PK) == 1 {
				fk.RefColumn = p.PK[0]
			}
		}
	}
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
	enumRe = regexp.MustCompile("(?is)[(`\"]*([a-z_][a-z0-9_]*)[`\"]*\\)?(?:::[a-z ]+)?\\)?" +
		"\\s*(?:=\\s*ANY|IN)\\b(.*)")
	valueRe  = regexp.MustCompile(`'((?:[^']|'')*)'`)
	numberRe = regexp.MustCompile(`-?\b\d+(?:\.\d+)?\b`)
	minRe    = regexp.MustCompile(checkedColumn + `\s*(>=?)\s*'?\(?` + checkedNumber)
	maxRe    = regexp.MustCompile(checkedColumn + `\s*(<=?)\s*'?\(?` + checkedNumber)
	// betweenRe is a range in MySQL and SQLite; PostgreSQL keeps it as two comparisons.
	betweenRe = regexp.MustCompile(checkedColumn + `\s+between\s+` + checkedNumber + `\s+and\s+` + checkedNumber)
	orRe      = regexp.MustCompile(`(?i)\bor\b`)
)

// The parts of a comparison of a check: the column, quoted or with its type, and the number.
const (
	checkedColumn = "(?i)[(`\"]*([a-z_][a-z0-9_]*)[`\"]*\\)?(?:::[a-z ]+)?"
	checkedNumber = `(-?\d+(?:\.\d+)?)`
)

// checkValues are the values of the list of a check: the quoted ones or, when there are none, the numbers, as in
// the IN (0, 1) that SQLAlchemy puts on every Boolean column.
func checkValues(list string) []string {
	var out []string
	for _, v := range valueRe.FindAllStringSubmatch(list, -1) {
		out = append(out, strings.ReplaceAll(v[1], "''", "'"))
	}
	if len(out) == 0 {
		out = numberRe.FindAllString(list, -1)
	}
	return out
}

// mysqlQuote matches the quotes of a check as MySQL gives them, (_utf8mb4\'A\'), once or twice escaped.
var mysqlQuote = regexp.MustCompile(`\\+'`)

// applyCheck understands the checks that decide which values are valid: a list of allowed values and the bounds of a
// number. Any other check is left to the database, which rejects a row that breaks it.
func applyCheck(t *Table, clause string) {
	clause = mysqlQuote.ReplaceAllString(clause, "'")
	if m := enumRe.FindStringSubmatch(clause); m != nil {
		if c, ok := t.Column(m[1]); ok {
			c.Enum = append(c.Enum, checkValues(m[2])...)
		}
		return
	}
	if m := betweenRe.FindStringSubmatch(clause); m != nil {
		if c, ok := t.Column(m[1]); ok {
			c.Min, c.Max = bound(m[2], 0), bound(m[3], 0)
		}
		return
	}
	if m := minRe.FindStringSubmatch(clause); m != nil {
		if c, ok := t.Column(m[1]); ok {
			c.Min = bound(m[3], map[string]float64{">": 1}[m[2]])
		}
	}
	if m := maxRe.FindStringSubmatch(clause); m != nil && !orRe.MatchString(clause) {
		if c, ok := t.Column(m[1]); ok {
			c.Max = bound(m[3], map[string]float64{"<": -1}[m[2]])
		}
	}
}

// bound reads a number of a check, moved when the check leaves it out.
func bound(number string, move float64) *float64 {
	v, _ := strconv.ParseFloat(number, 64)
	v += move
	return &v
}

// keyless takes the column id as the key of a table that declares none, as the migration that writes uuid('id') and
// forgets that it is the key: its rows were found by another column (wareshouse-management-system).
func keyless(s *Schema) {
	for i := range s.Tables {
		if t := &s.Tables[i]; len(t.PK) == 0 {
			if c, ok := t.Column("id"); ok {
				t.PK = []string{c.Name}
			}
		}
	}
}
