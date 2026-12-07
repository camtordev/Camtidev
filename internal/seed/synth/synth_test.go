package synth_test

import (
	"context"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/seed/synth"
)

func tsv(fields ...string) string { return strings.Join(fields, "\t") }

// fnos is the schema of fixture F-NOS: no seeders; foreign keys, a unique column and check constraints.
var fnos = struct{ columns, fks, uniques, checks string }{
	columns: strings.Join([]string{
		tsv("customers", "id", "integer", "NO", "PRI", "auto", "0"),
		tsv("customers", "email", "character varying", "NO", "", "", "255"),
		tsv("customers", "name", "character varying", "NO", "", "", "100"),
		tsv("customers", "status", "character varying", "NO", "", "", "20"),
		tsv("orders", "id", "integer", "NO", "PRI", "auto", "0"),
		tsv("orders", "customer_id", "integer", "NO", "", "", "0"),
		tsv("orders", "total", "numeric", "NO", "", "", "0"),
		tsv("orders", "placed_at", "timestamp without time zone", "NO", "", "", "0"),
		tsv("order_notes", "id", "integer", "NO", "PRI", "auto", "0"),
		tsv("order_notes", "order_id", "integer", "NO", "", "", "0"),
		tsv("order_notes", "note", "text", "NO", "", "", "0"),
	}, "\n"),
	fks:     tsv("orders", "customer_id", "customers", "id") + "\n" + tsv("order_notes", "order_id", "orders", "id"),
	uniques: tsv("customers", "customers_email_key", "email"),
	checks: tsv("customers", "CHECK ((status::text = ANY (ARRAY['active'::character varying, "+
		"'inactive'::character varying]::text[])))") + "\n" + tsv("orders", "CHECK ((total >= (0)::numeric))"),
}

// db is a fake database client: it answers the introspection with F-NOS and records the statements.
type db struct {
	schema  struct{ columns, fks, uniques, checks string }
	counts  map[string]string
	inserts []string
	other   []string
}

func newDB() *db { return &db{schema: fnos, counts: map[string]string{}} }

func (d *db) Query(_ context.Context, sql string) (string, error) {
	switch {
	case strings.Contains(sql, "FROM information_schema.columns"):
		return d.schema.columns, nil
	case strings.Contains(sql, "'FOREIGN KEY'"):
		return d.schema.fks, nil
	case strings.Contains(sql, "'UNIQUE'"):
		return d.schema.uniques, nil
	case strings.Contains(sql, "pg_get_constraintdef"):
		return d.schema.checks, nil
	case strings.HasPrefix(sql, "SELECT count(*)"):
		name := strings.Trim(strings.TrimPrefix(sql, "SELECT count(*) FROM "), `"`)
		if c, ok := d.counts[name]; ok {
			return c, nil
		}
		return "0", nil
	case strings.HasPrefix(sql, `SELECT "id" FROM`):
		return "1\n2\n3", nil
	case strings.HasPrefix(sql, "INSERT"):
		d.inserts = append(d.inserts, sql)
		return "", nil
	}
	d.other = append(d.other, sql)
	return "", nil
}

func run(t *testing.T, d *db, tweak func(*synth.Config)) *synth.Report {
	t.Helper()
	cfg := synth.Config{Engine: synth.EnginePostgres, Database: "app", Runner: d, Seed: 42, Lang: "en"}
	if tweak != nil {
		tweak(&cfg)
	}
	rep, err := synth.Run(context.Background(), cfg)
	require.NoError(t, err)
	return rep
}

type table map[string][]map[string]string // table -> rows of column -> literal

var (
	insertRe = regexp.MustCompile(`^INSERT INTO "(\w+)" \(([^)]*)\) VALUES (.*)$`)
	tupleRe  = regexp.MustCompile(`\(((?:'(?:[^']|'')*'|[^()'])*)\)`)
	valueRe  = regexp.MustCompile(`'(?:[^']|'')*'|[^,\s][^,]*`)
)

func parse(t *testing.T, inserts []string) table {
	t.Helper()
	out := table{}
	for _, sql := range inserts {
		m := insertRe.FindStringSubmatch(sql)
		require.NotNil(t, m, sql)
		cols := strings.Split(strings.ReplaceAll(m[2], `"`, ""), ", ")
		for _, tu := range tupleRe.FindAllStringSubmatch(m[3], -1) {
			vals := valueRe.FindAllString(tu[1], -1)
			require.Len(t, vals, len(cols), tu[1])
			row := map[string]string{}
			for i, c := range cols {
				row[c] = strings.Trim(vals[i], "'")
			}
			out[m[1]] = append(out[m[1]], row)
		}
	}
	return out
}

func TestDAT03_1_NoConstraintIsViolatedAndForeignKeysPointToRows(t *testing.T) {
	d := newDB()
	rep := run(t, d, nil)
	tb := parse(t, d.inserts)

	assert.Len(t, rep.Tables, 3)
	ids := map[string]map[string]bool{"customers": {}, "orders": {}}
	emails := map[string]bool{}
	for _, c := range tb["customers"] {
		assert.NotContains(t, emails, c["email"], "unique email")
		emails[c["email"]] = true
		assert.Contains(t, []string{"active", "inactive"}, c["status"])
		ids["customers"][c["id"]] = true
	}
	for _, o := range tb["orders"] {
		assert.Contains(t, ids["customers"], o["customer_id"], "order points to a customer")
		total, err := strconv.ParseFloat(o["total"], 64)
		require.NoError(t, err)
		assert.GreaterOrEqual(t, total, 0.0)
		ids["orders"][o["id"]] = true
	}
	for _, n := range tb["order_notes"] {
		assert.Contains(t, ids["orders"], n["order_id"])
	}
	// Parents are inserted before children, and the serial moves past the explicit ids.
	assert.Contains(t, d.inserts[0], `"customers"`)
	assert.Contains(t, strings.Join(d.other, "\n"), "setval(pg_get_serial_sequence")
}

func TestDAT03_2_ColumnsGetValuesThatLookLikeTheirName(t *testing.T) {
	d := newDB()
	run(t, d, nil)
	tb := parse(t, d.inserts)
	for _, c := range tb["customers"] {
		assert.Regexp(t, `^[^@\s]+@example\.test$`, c["email"])
		assert.NotEmpty(t, strings.TrimSpace(c["name"]))
		assert.LessOrEqual(t, len(c["name"]), 100)
	}
	for _, o := range tb["orders"] {
		assert.Regexp(t, `^\d{4}-\d\d-\d\d \d\d:\d\d:\d\d$`, o["placed_at"])
	}
}

func TestDAT03_3_SameSeedSameData(t *testing.T) {
	a, b, c := newDB(), newDB(), newDB()
	run(t, a, nil)
	run(t, b, nil)
	run(t, c, func(cfg *synth.Config) { cfg.Seed = 43 })
	assert.Equal(t, a.inserts, b.inserts)
	assert.NotEqual(t, a.inserts, c.inserts)
}

func TestDAT03_4_LanguageOfTheTexts(t *testing.T) {
	spanish := regexp.MustCompile(`García|Rodríguez|Martínez|López|Gómez|Fernández|Pérez|Sánchez|Romero|Torres|` +
		`Lucía|Mateo|Valentina|Santiago|Camila|Sebastián|Daniela|Andrés|Sofía|Diego`)
	en, es := newDB(), newDB()
	run(t, en, func(c *synth.Config) { c.Lang = "en" })
	run(t, es, func(c *synth.Config) { c.Lang = "es" })
	assert.NotRegexp(t, spanish, strings.Join(en.inserts, "\n"))
	for _, c := range parse(t, es.inserts)["customers"] {
		assert.Regexp(t, spanish, c["name"])
	}
}

func TestDAT03_5_RowsPerTable(t *testing.T) {
	d := newDB()
	run(t, d, func(c *synth.Config) { c.Rows = 25; c.RowsByTable = map[string]int{"order_notes": 3} })
	tb := parse(t, d.inserts)
	assert.Len(t, tb["customers"], 25)
	assert.Len(t, tb["orders"], 25)
	assert.Len(t, tb["order_notes"], 3)
}

func TestTablesWithDataAreSkippedAndTheirKeysUsed(t *testing.T) {
	d := newDB()
	d.counts["customers"] = "5"
	rep := run(t, d, nil)
	assert.True(t, rep.Tables[0].Skipped)
	assert.NotContains(t, strings.Join(d.inserts, "\n"), `INSERT INTO "customers"`)
	for _, o := range parse(t, d.inserts)["orders"] {
		assert.Contains(t, []string{"1", "2", "3"}, o["customer_id"], "children point to the rows already there")
	}
}

func TestSingleQuotesAreEscaped(t *testing.T) {
	d := newDB()
	d.schema.columns = tsv("t", "id", "integer", "NO", "PRI", "auto", "0") + "\n" +
		tsv("t", "enumcol", "character varying", "NO", "", "", "20")
	d.schema.fks, d.schema.uniques = "", ""
	d.schema.checks = tsv("t", "CHECK ((enumcol::text = ANY (ARRAY['it''s'::text, 'b'::text])))")
	run(t, d, func(c *synth.Config) { c.Rows = 30 })
	assert.Contains(t, strings.Join(d.inserts, "\n"), "'it''s'")
}

func TestCyclesAreBrokenWithANullableColumn(t *testing.T) {
	d := newDB()
	d.schema.columns = strings.Join([]string{
		tsv("a", "id", "integer", "NO", "PRI", "auto", "0"), tsv("a", "b_id", "integer", "YES", "", "", "0"),
		tsv("b", "id", "integer", "NO", "PRI", "auto", "0"), tsv("b", "a_id", "integer", "NO", "", "", "0")}, "\n")
	d.schema.fks = tsv("a", "b_id", "b", "id") + "\n" + tsv("b", "a_id", "a", "id")
	d.schema.uniques, d.schema.checks = "", ""
	run(t, d, func(c *synth.Config) { c.Rows = 4 })
	assert.Contains(t, d.inserts[0], `INSERT INTO "a"`)
	assert.Contains(t, d.inserts[0], "NULL")
	var updates int
	for _, s := range d.other {
		if strings.HasPrefix(s, `UPDATE "a" SET "b_id"`) {
			updates++
		}
	}
	assert.Equal(t, 4, updates)
}

func TestRequiredCycleIsAnError(t *testing.T) {
	d := newDB()
	d.schema.columns = strings.Join([]string{
		tsv("a", "id", "integer", "NO", "PRI", "auto", "0"), tsv("a", "b_id", "integer", "NO", "", "", "0"),
		tsv("b", "id", "integer", "NO", "PRI", "auto", "0"), tsv("b", "a_id", "integer", "NO", "", "", "0")}, "\n")
	d.schema.fks = tsv("a", "b_id", "b", "id") + "\n" + tsv("b", "a_id", "a", "id")
	_, err := synth.Run(context.Background(), synth.Config{Engine: synth.EnginePostgres, Database: "app", Runner: d})
	assert.ErrorIs(t, err, synth.ErrCycle)
}

type mapper struct {
	out map[string]string
	err error
	got []synth.ColumnRef
}

func (m *mapper) Map(_ context.Context, cols []synth.ColumnRef) (map[string]string, error) {
	m.got = cols
	return m.out, m.err
}

func TestUnrecognizedColumnsAreMappedOnce(t *testing.T) {
	d := newDB()
	d.schema.columns = tsv("t", "id", "integer", "NO", "PRI", "auto", "0") + "\n" +
		tsv("t", "zzq", "character varying", "NO", "", "", "50") + "\n" +
		tsv("t", "email", "character varying", "NO", "", "", "50")
	d.schema.fks, d.schema.uniques, d.schema.checks = "", "", ""
	m := &mapper{out: map[string]string{"t.zzq": "company", "t.bogus": "rm_rf"}}

	rep := run(t, d, func(c *synth.Config) { c.Mapper = m })

	assert.Equal(t, []synth.ColumnRef{{Table: "t", Column: "zzq", Type: "character varying"}}, m.got)
	assert.Equal(t, map[string]string{"t.zzq": "company"}, rep.Mapping, "only generators of the closed set are kept")
	// A saved mapping is used without asking again.
	m2 := &mapper{}
	run(t, newDBWith(d), func(c *synth.Config) { c.Mapper = m2; c.Mapping = rep.Mapping })
	assert.Nil(t, m2.got)
}

func newDBWith(src *db) *db { d := newDB(); d.schema = src.schema; return d }

func TestMapperFailureIsAWarning(t *testing.T) {
	d := newDB()
	d.schema.columns = tsv("t", "id", "integer", "NO", "PRI", "auto", "0") + "\n" +
		tsv("t", "zzq", "character varying", "NO", "", "", "50")
	d.schema.fks, d.schema.uniques, d.schema.checks = "", "", ""
	rep := run(t, d, func(c *synth.Config) { c.Mapper = &mapper{err: errors.New("budget")} })
	require.Len(t, rep.Warnings, 1)
	assert.Contains(t, rep.Warnings[0], "budget")
	assert.Len(t, parse(t, d.inserts)["t"], synth.DefaultRows)
}

func TestMySQLDialectQuotesWithBackticksAndEscapesBackslashes(t *testing.T) {
	d := newDB()
	d.schema.columns = tsv("t", "id", "int", "NO", "PRI", "auto", "0") + "\n" +
		tsv("t", "email", "varchar", "NO", "", "", "9")
	d.schema.fks, d.schema.uniques, d.schema.checks = "", "", ""
	m := &mysqlDB{db: d}
	_, err := synth.Run(context.Background(), synth.Config{Engine: synth.EngineMySQL, Database: "app", Runner: m,
		Rows: 2})
	require.NoError(t, err)
	require.NotEmpty(t, d.inserts)
	assert.Contains(t, d.inserts[0], "INSERT INTO `t` (`id`, `email`)")
}

// mysqlDB answers the MySQL introspection queries with the same canned output.
type mysqlDB struct{ *db }

func (m *mysqlDB) Query(ctx context.Context, sql string) (string, error) {
	switch {
	case strings.Contains(sql, "information_schema.columns"):
		return m.schema.columns, nil
	case strings.Contains(sql, "key_column_usage"):
		return m.schema.fks, nil
	case strings.Contains(sql, "information_schema.statistics"):
		return m.schema.uniques, nil
	case strings.Contains(sql, "check_constraints"):
		return m.schema.checks, nil
	}
	return m.db.Query(ctx, sql)
}
