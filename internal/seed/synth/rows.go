package synth

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

type deferredRow struct {
	table string
	fk    FK
	pk    map[string]any
}

// generate draws up to n valid rows of t. It stops at the last row that fits when the constraints leave no other, as a
// table of followers with a single user: fewer rows are better than no system to explore.
func (r *run) generate(t *Table, n int) ([]map[string]any, error) {
	groups := uniqueGroups(t)
	seen := make([]map[string]bool, len(groups))
	for i := range seen {
		seen[i] = map[string]bool{}
	}
	rows := make([]map[string]any, 0, n)
	for i := 0; i < n; i++ {
		row, err := r.validRow(t, i, rows, groups, seen)
		if errors.Is(err, ErrConstraint) {
			r.rep.Warnings = append(r.rep.Warnings, fmt.Sprintf("%s has %d of %d rows: %v", t.Name, i, n, err))
			break
		}
		if err != nil {
			return nil, err
		}
		rows = append(rows, row)
	}
	return rows, nil
}

// distinctFrom is the attempt from which the values of a row are made distinct on purpose.
const distinctFrom = 10

func uniqueGroups(t *Table) [][]string {
	var g [][]string
	if len(t.PK) > 0 {
		g = append(g, t.PK)
	}
	return append(g, t.Uniques...)
}

func groupKey(row map[string]any, cols []string) string {
	parts := make([]string, len(cols))
	for i, c := range cols {
		parts[i] = plainLetters.Replace(strings.ToLower(strings.TrimSpace(fmt.Sprint(row[c]))))
	}
	return strings.Join(parts, "\x00")
}

// plainLetters removes the accents of the words: MySQL takes "luz", "LUZ" and "lúz" for the same key.
var plainLetters = strings.NewReplacer("á", "a", "é", "e", "í", "i", "ó", "o", "ú", "u", "ü", "u", "ñ", "n")

// validRow redraws the row until it is unique in every group; from the tenth attempt it makes the values distinct
// on purpose, so a column with few possible values still gets its rows.
func (r *run) validRow(t *Table, i int, prev []map[string]any, groups [][]string, seen []map[string]bool) (
	map[string]any, error) {
	for attempt := 0; attempt < maxAttempts; attempt++ {
		row, err := r.build(t, i, attempt, prev)
		if err != nil {
			return nil, err
		}
		if !fits(row, groups, seen) {
			continue
		}
		for gi, cols := range groups {
			if !hasNull(row, cols) {
				seen[gi][groupKey(row, cols)] = true
			}
		}
		return row, nil
	}
	return nil, fmt.Errorf("%w: table %s, row %d", ErrConstraint, t.Name, i+1)
}

// hasNull reports whether a row has no value in one of the columns: the databases take any number of those as distinct.
func hasNull(row map[string]any, cols []string) bool {
	return slices.ContainsFunc(cols, func(c string) bool { return row[c] == nil })
}

func fits(row map[string]any, groups [][]string, seen []map[string]bool) bool {
	for gi, cols := range groups {
		if !hasNull(row, cols) && seen[gi][groupKey(row, cols)] {
			return false
		}
	}
	return true
}

func (r *run) build(t *Table, i, attempt int, prev []map[string]any) (map[string]any, error) {
	row := map[string]any{}
	fks := map[string]FK{}
	for _, fk := range t.FKs {
		fks[fk.Column] = fk
	}
	for _, c := range t.Columns {
		if _, isFK := fks[c.Name]; !isFK {
			row[c.Name] = r.plain(t, c, i, attempt)
		}
	}
	// Foreign keys come last so a table that refers to itself can use the key of its own row.
	for _, c := range t.Columns {
		if fk, isFK := fks[c.Name]; isFK {
			if c.Nullable && attempt >= distinctFrom && mustDiffer(t, c) {
				row[c.Name] = nil // every parent has its row already: one user, one teacher (cbt-flask)
				continue
			}
			v, err := r.fkValue(t, c, fk, i, attempt, row, prev)
			if err != nil {
				return nil, err
			}
			row[c.Name] = v
		}
	}
	return row, nil
}

// mustDiffer reports whether the values of c have to be different from each other and a number can make them so: a date
// or a UUID with something added is not one any more.
func mustDiffer(t *Table, c Column) bool {
	return momentOf(c) == "" && c.Type != "uuid" && slices.ContainsFunc(uniqueGroups(t), func(cols []string) bool {
		return slices.Contains(cols, c.Name)
	})
}

func (r *run) plain(t *Table, c Column, i, attempt int) any {
	if c.Auto || (len(t.PK) == 1 && t.PK[0] == c.Name && isInt(c.Type)) {
		return i + 1
	}
	if v := r.ofRoles(c, i); v != "" {
		return v
	}
	if strings.EqualFold(c.Type, "array") {
		return "{}" // of any type
	}
	if isTextKey(t, c) {
		return shorten(fmt.Sprint(r.g.value("uuid", Column{Name: c.Name, Type: "uuid"})), textKeyLen(c))
	}
	name, _ := kindOf(c)
	if m, ok := r.rep.Mapping[t.Name+"."+c.Name]; ok {
		name = m
	}
	v := r.g.value(name, c)
	if attempt < distinctFrom || !mustDiffer(t, c) {
		return v
	}
	const step = 61 // each attempt tries another number, since a short one may be the text of a row before
	mark := strconv.Itoa(i + 1 + (attempt-distinctFrom)*step)
	switch x := v.(type) {
	case string:
		if at := strings.IndexByte(x, '@'); at > 0 {
			return distinct(x[:at], mark, max(c.Len-len(x[at:]), 0)) + x[at:]
		}
		return distinct(x, "-"+mark, c.Len)
	case int:
		if c.Type == "tinyint" { // its largest value is 127
			return (x + i) % intMax(c)
		}
		return x + (i+1)*1000
	}
	return v
}

// distinct ends text with mark, cutting it to fit in limit (0 is none). Where not even the mark fits, as in a code of
// two letters, the text is only the number, in letters and digits.
func distinct(text, mark string, limit int) string {
	switch {
	case limit == 0 || len(text)+len(mark) <= limit:
		return text + mark
	case len(mark) < limit:
		return shorten(text, limit-len(mark)) + mark
	}
	n, _ := strconv.ParseInt(strings.TrimPrefix(mark, "-"), 10, 64)
	return shorten(strings.ToUpper(strconv.FormatInt(n, 36)), limit)
}

func (r *run) fkValue(t *Table, c Column, fk FK, i, attempt int, row map[string]any,
	prev []map[string]any) (any, error) {
	for _, d := range r.deferred {
		if d.Table == t.Name && d.Column == fk.Column {
			return nil, nil
		}
	}
	candidates := r.rows[fk.RefTable]
	if fk.RefTable == t.Name {
		candidates = prev
		if len(prev) == 0 {
			if own, ok := row[fk.RefColumn]; ok {
				return own, nil
			}
		}
	}
	if len(candidates) == 0 {
		if c.Nullable {
			return nil, nil
		}
		return nil, fmt.Errorf("%w: %s.%s needs rows in %s", ErrConstraint, t.Name, c.Name, fk.RefTable)
	}
	if attempt > 0 || fk.RefTable == t.Name {
		return candidates[r.g.f.IntN(len(candidates))][fk.RefColumn], nil
	}
	// The parents take turns: each one gets its rows before any gets one more, so none is left without and, with as
	// many rows as parents, there is one for each.
	return candidates[(i+r.turnOf(t.Name, fk.Column, len(candidates)))%len(candidates)][fk.RefColumn], nil
}

// turnOf is the parent where the turns of a column start, so that the columns of a table do not go together.
func (r *run) turnOf(table, column string, parents int) int {
	key := table + "." + column
	if _, ok := r.turns[key]; !ok {
		r.turns[key] = r.g.f.IntN(parents)
	}
	return r.turns[key]
}

func (r *run) insert(ctx context.Context, t *Table, rows []map[string]any) error {
	cols := make([]string, len(t.Columns))
	for i, c := range t.Columns {
		cols[i] = c.Name
	}
	data := make([][]any, len(rows))
	for ri, row := range rows {
		data[ri] = make([]any, len(cols))
		for ci, c := range cols {
			data[ri][ci] = row[c]
		}
		r.noteDeferred(t, row)
	}
	for _, sql := range r.d.inserts(t.Name, cols, data) {
		if _, err := r.cfg.Runner.Query(ctx, sql); err != nil {
			return fmt.Errorf("synth: insert into %s: %w", t.Name, err)
		}
	}
	return r.syncSequence(ctx, t)
}

func (r *run) noteDeferred(t *Table, row map[string]any) {
	for _, d := range r.deferred {
		if d.Table != t.Name {
			continue
		}
		pk := map[string]any{}
		for _, c := range t.PK {
			pk[c] = row[c]
		}
		r.deferredRows = append(r.deferredRows, deferredRow{table: t.Name, fk: d.FK, pk: pk})
	}
}

// syncSequence moves the serial of PostgreSQL past the ids that were inserted explicitly.
func (r *run) syncSequence(ctx context.Context, t *Table) error {
	if r.cfg.Engine != EnginePostgres || len(t.PK) != 1 {
		return nil
	}
	if c, ok := t.Column(t.PK[0]); !ok || !c.Auto {
		return nil
	}
	sql := fmt.Sprintf("SELECT setval(pg_get_serial_sequence('%s', '%s'), (SELECT max(%s) FROM %s))",
		r.d.ident(t.Name), t.PK[0], r.d.ident(t.PK[0]), r.d.ident(t.Name))
	if _, err := r.cfg.Runner.Query(ctx, sql); err != nil {
		return fmt.Errorf("synth: sequence of %s: %w", t.Name, err)
	}
	return nil
}

// fillDeferred completes the foreign keys that were left NULL to break a cycle.
func (r *run) fillDeferred(ctx context.Context) error {
	for _, d := range r.deferredRows {
		parents := r.rows[d.fk.RefTable]
		if len(parents) == 0 || len(d.pk) == 0 {
			r.rep.Warnings = append(r.rep.Warnings, fmt.Sprintf("%s.%s left NULL", d.table, d.fk.Column))
			continue
		}
		var where []string
		for _, c := range sortedKeys(d.pk) {
			where = append(where, r.d.ident(c)+" = "+r.d.literal(d.pk[c]))
		}
		sql := fmt.Sprintf("UPDATE %s SET %s = %s WHERE %s", r.d.ident(d.table), r.d.ident(d.fk.Column),
			r.d.literal(parents[r.g.f.IntN(len(parents))][d.fk.RefColumn]), strings.Join(where, " AND "))
		if _, err := r.cfg.Runner.Query(ctx, sql); err != nil {
			return fmt.Errorf("synth: complete %s.%s: %w", d.table, d.fk.Column, err)
		}
	}
	return nil
}
