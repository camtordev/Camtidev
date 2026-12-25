package synth

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// DefaultRows is the number of rows per table when config.yml says nothing.
const DefaultRows = 20

// maxAttempts is how many times a row is redrawn when it breaks a constraint.
const maxAttempts = 30

// ErrConstraint is returned when no valid row could be drawn for a table.
var ErrConstraint = errors.New("synth: could not draw a row that satisfies the constraints")

// Config configures Run.
type Config struct {
	Engine, Database string
	Runner           Runner
	// Seed makes the data reproducible; the caller derives it from the project key.
	Seed int64
	// Lang is the language of the texts ("en", "es").
	Lang string
	// Rows is the number of rows per table; 0 is DefaultRows. RowsByTable overrides it per table.
	Rows        int
	RowsByTable map[string]int
	// Mapping maps "table.column" to a generator name, from the recipe or from the language model.
	Mapping map[string]string
	// Mapper is asked once for the columns that no rule recognizes and that Mapping does not cover; may be nil.
	Mapper Mapper
	// Roles are the names of the roles of config.yml, and RoleWords the ones that the code of the application uses, for
	// the table with the roles of the users.
	Roles, RoleWords []string
	// RoleOf is the role of each test user, by its login.
	RoleOf map[string]string
	// Single reports, when it is set, whether a table has at most one row for each user.
	Single func(table string) bool
	// States are the words that the code uses for the states of its records, the most used first.
	States []State
}

// TableReport is what was generated for a table.
type TableReport struct {
	Name string `json:"name"`
	Rows int    `json:"rows"`
	// Skipped is true when the table already had rows (the seeders of the project came first) or when it is
	// bookkeeping of a framework; Reason says which.
	Skipped bool   `json:"skipped,omitempty"`
	Reason  string `json:"reason,omitempty"`
}

// Reasons of a skipped table.
const (
	ReasonHasRows   = "has rows"
	ReasonFramework = "framework table"
	ReasonRefused   = "refused by the database"
)

// frameworkTables are bookkeeping of frameworks, never data of the application: fake rows there would break the
// next migration (migration history), or reach the application as sessions, cache entries or queued jobs. A name
// that an application could also use needs the column that marks the framework's table (Laravel's payload).
var frameworkTables = map[string]string{
	"django_migrations": "", "django_session": "", "alembic_version": "", "schema_migrations": "",
	"ar_internal_metadata": "", "flyway_schema_history": "", "knex_migrations": "", "knex_migrations_lock": "",
	"failed_jobs": "", "job_batches": "", "cache_locks": "", "migrations": "migration", "jobs": "payload",
	"sessions": "payload", "cache": "expiration",
}

// frameworkPrefixes start the tables of Rails engines (Active Storage, Action Text and Action Mailbox). Their rows
// point to any record of the application and to files on disk, so a fake one breaks the page that shows the record.
var frameworkPrefixes = []string{"active_storage_", "action_text_", "action_mailbox_"}

func isFrameworkTable(t *Table) bool {
	if slices.ContainsFunc(frameworkPrefixes, func(p string) bool { return strings.HasPrefix(t.Name, p) }) {
		return true
	}
	marker, ok := frameworkTables[t.Name]
	if !ok {
		return false
	}
	_, has := t.Column(marker)
	return marker == "" || has
}

// Report is the result of Run.
type Report struct {
	Tables []TableReport `json:"tables"`
	// Mapping is the mapping to save in the recipe (column_mapping), including what the model added.
	Mapping  map[string]string `json:"mapping,omitempty"`
	Warnings []string          `json:"warnings,omitempty"`
}

// Run fills the empty tables of the database, parents before children.
func Run(ctx context.Context, cfg Config) (*Report, error) {
	schema, err := Introspect(ctx, cfg.Runner, cfg.Engine, cfg.Database)
	if err != nil {
		return nil, err
	}
	withStates(&schema, cfg.States)
	order, deferred, err := Order(schema)
	if err != nil {
		return nil, err
	}
	r := &run{cfg: cfg, schema: schema, d: dialect{cfg.Engine}, g: newGen(cfg.Seed, cfg.Lang),
		rep: &Report{Mapping: map[string]string{}}, rows: map[string][]map[string]any{}, turns: map[string]int{},
		deferred: deferred}
	for k, v := range cfg.Mapping {
		r.rep.Mapping[k] = v
	}
	if err := r.askMapper(ctx, order); err != nil {
		return nil, err
	}
	for _, name := range order {
		if err := r.table(ctx, name); err != nil {
			return r.rep, err
		}
	}
	return r.rep, r.fillDeferred(ctx)
}

type run struct {
	cfg      Config
	schema   Schema
	d        dialect
	g        *gen
	rep      *Report
	rows     map[string][]map[string]any // generated or loaded rows by table, for the foreign keys
	deferred []Deferred
	// titles are the names of the first rows of the table that is being filled, when it is the one of the roles.
	titles []string
	// deferredRows are the rows whose deferred foreign key is completed at the end.
	deferredRows []deferredRow
	// turns is the parent where each foreign key starts, by table and column.
	turns map[string]int
}

func (r *run) rowsFor(name string) int {
	if n, ok := r.cfg.RowsByTable[name]; ok {
		return n
	}
	if r.cfg.Rows > 0 {
		return r.cfg.Rows
	}
	return DefaultRows
}

func (r *run) table(ctx context.Context, name string) error {
	t, _ := r.schema.Table(name)
	if isFrameworkTable(t) {
		r.rep.Tables = append(r.rep.Tables, TableReport{Name: name, Skipped: true, Reason: ReasonFramework})
		return r.loadKeys(ctx, t)
	}
	out, err := r.cfg.Runner.Query(ctx, "SELECT count(*) FROM "+r.d.ident(name))
	if err != nil {
		return fmt.Errorf("synth: count %s: %w", name, err)
	}
	if strings.TrimSpace(out) != "0" {
		r.rep.Tables = append(r.rep.Tables, TableReport{Name: name, Skipped: true, Reason: ReasonHasRows})
		return r.loadKeys(ctx, t)
	}
	names, n := r.roleNames(t), r.rowsFor(name)
	if _, fixed := r.cfg.RowsByTable[name]; len(names) > 0 && !fixed {
		n = len(names) // a role that nobody named is one more thing to explain
	}
	r.titles = names
	gen, err := r.generate(t, n)
	if err != nil {
		return err
	}
	if len(gen) > 0 {
		pending := len(r.deferredRows)
		if err := r.insert(ctx, t, gen); err != nil {
			r.deferredRows = r.deferredRows[:pending]
			return r.leaveTable(ctx, t, err)
		}
	}
	r.rows[name] = gen
	r.rep.Tables = append(r.rep.Tables, TableReport{Name: name, Rows: len(gen)})
	return nil
}

// leaveTable goes on after a table that the database refused, for a rule that its schema does not show: a system with
// one empty table is worth exploring. Its children use the rows that did get in.
func (r *run) leaveTable(ctx context.Context, t *Table, cause error) error {
	if ctx.Err() != nil {
		return cause
	}
	r.rep.Warnings = append(r.rep.Warnings, cause.Error())
	r.rep.Tables = append(r.rep.Tables, TableReport{Name: t.Name, Skipped: true, Reason: ReasonRefused})
	return r.loadKeys(ctx, t)
}

// loadKeys reads the key values of a table that already has data, so its children can point to them.
func (r *run) loadKeys(ctx context.Context, t *Table) error {
	cols := map[string]bool{}
	for _, tt := range r.schema.Tables {
		for _, fk := range tt.FKs {
			if fk.RefTable == t.Name {
				cols[fk.RefColumn] = true
			}
		}
	}
	for _, c := range slices.Sorted(maps.Keys(cols)) {
		out, err := r.cfg.Runner.Query(ctx, fmt.Sprintf("SELECT %s FROM %s ORDER BY %s LIMIT 1000",
			r.d.ident(c), r.d.ident(t.Name), r.d.ident(c)))
		if err != nil {
			return fmt.Errorf("synth: read keys of %s: %w", t.Name, err)
		}
		for i, line := range rows(out) {
			if i >= len(r.rows[t.Name]) {
				r.rows[t.Name] = append(r.rows[t.Name], map[string]any{})
			}
			r.rows[t.Name][i][c] = line[0]
		}
	}
	return nil
}
