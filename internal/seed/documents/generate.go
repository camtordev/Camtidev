package documents

import (
	"fmt"
	"hash/fnv"
	"slices"
	"strings"

	"github.com/camtordev/bunji/internal/seed/synth"
)

const (
	// maxAttempts is how many times a document is redrawn when it repeats a unique value; from distinctAttempt on, its
	// values are made distinct on purpose.
	maxAttempts     = 30
	distinctAttempt = 10
	// maxItems is the longest list that is generated.
	maxItems = 3
)

// generator makes the documents of the models, parents first.
type generator struct {
	cfg      Config
	existing map[string][]any
	rep      *synth.Report
	// ids are the identifiers of each model: the ones its collection had, or the generated ones.
	ids map[string][]any
	// known are the models of the application; a reference to another one points to nothing.
	known map[string]bool
	// made are the logins of the test users that have a document.
	made map[string]bool
}

func newGenerator(cfg Config, d description, rep *synth.Report) *generator {
	g := &generator{cfg: cfg, existing: d.Collections, rep: rep, ids: map[string][]any{}, known: map[string]bool{},
		made: map[string]bool{}}
	for _, m := range d.Models {
		g.known[m.Name] = true
	}
	return g
}

// run returns the documents of each model whose collection is empty.
func (g *generator) run(models []*model) []batch {
	planned := map[*model][]any{}
	for _, m := range models {
		planned[m] = g.plan(m)
	}
	var out []batch
	for _, m := range models {
		if len(planned[m]) == 0 {
			continue
		}
		docs := g.documents(m, planned[m])
		g.accounts(m, docs)
		g.ids[m.Name] = g.ids[m.Name][:len(docs)]
		out = append(out, batch{Model: m.Name, Docs: docs, collection: m.Collection})
	}
	return out
}

// plan decides whether a model gets documents and gives them their identifiers, so two models that point to each other
// can be filled in one pass.
func (g *generator) plan(m *model) []any {
	reason := ""
	switch have := g.existing[m.Collection]; {
	case len(have) > 0:
		g.ids[m.Name], reason = have, synth.ReasonHasRows
	case m.View:
		reason = ReasonView
	case m.Expires:
		reason = ReasonExpires
	}
	if reason != "" {
		g.note(synth.TableReport{Name: m.Collection, Skipped: true, Reason: reason})
		return nil
	}
	g.note(synth.TableReport{Name: m.Collection})
	if m.Abstract {
		return nil
	}
	v := &values{Values: synth.NewValues(g.seed(m.Name+" ids"), g.cfg.Lang)}
	ids := make([]any, g.rows(m.Collection))
	for i := range ids {
		ids[i] = v.identifier(m.id(), i)
	}
	g.ids[m.Name] = ids
	if m.Base != "" {
		g.ids[m.Base] = append(g.ids[m.Base], ids...)
	}
	return ids
}

// note adds a collection to the report once: discriminators share it.
func (g *generator) note(t synth.TableReport) {
	if !slices.ContainsFunc(g.rep.Tables, func(o synth.TableReport) bool { return o.Name == t.Name }) {
		g.rep.Tables = append(g.rep.Tables, t)
	}
}

// seed gives each model its own values, so changing a model does not change the documents of the others.
func (g *generator) seed(name string) int64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte(name))
	return g.cfg.Seed ^ int64(h.Sum64()>>1)
}

func (g *generator) rows(collection string) int {
	if n, ok := g.cfg.RowsByTable[collection]; ok {
		return n
	}
	if g.cfg.Rows > 0 {
		return g.cfg.Rows
	}
	return synth.DefaultRows
}

// documents makes one document per identifier, fewer when the unique indexes leave no other.
func (g *generator) documents(m *model, ids []any) []map[string]any {
	b := &builder{g: g, m: m, v: &values{Values: synth.NewValues(g.seed(m.Name), g.cfg.Lang), model: m.Name}}
	seen := make([]map[string]bool, len(m.Uniques))
	for i := range seen {
		seen[i] = map[string]bool{}
	}
	docs := make([]map[string]any, 0, len(ids))
	for i := range ids {
		doc := b.unique(i, seen)
		if doc == nil {
			g.rep.Warnings = append(g.rep.Warnings, fmt.Sprintf("%s has %d of %d documents: its unique values ran out",
				m.Collection, i, len(ids)))
			break
		}
		docs = append(docs, doc)
	}
	return docs
}

// builder makes the documents of one model.
type builder struct {
	g *generator
	m *model
	v *values
	// row is the number of the document and distinct asks for values that no other document has.
	row      int
	distinct bool
}

// unique returns document i, or nil when every attempt repeats a value of a unique index.
func (b *builder) unique(i int, seen []map[string]bool) map[string]any {
	b.row = i
	for attempt := range maxAttempts {
		b.distinct = attempt >= distinctAttempt
		doc := b.object(b.m.Fields, "")
		doc[idField] = b.g.ids[b.m.Name][i]
		keys := make([][]string, len(b.m.Uniques))
		repeated := false
		for u, paths := range b.m.Uniques {
			keys[u] = uniqueKeys(doc, paths)
			repeated = repeated || slices.ContainsFunc(keys[u], func(k string) bool { return seen[u][k] })
		}
		if repeated {
			continue
		}
		for u := range keys {
			for _, k := range keys[u] {
				seen[u][k] = true
			}
		}
		return doc
	}
	return nil
}

// uniqueKeys returns the keys of doc in a unique index: one, or one per element when the path crosses a list.
func uniqueKeys(doc map[string]any, paths []string) []string {
	keys := []string{""}
	for _, p := range paths {
		var next []string
		for _, v := range lookup(doc, strings.Split(p, ".")) {
			for _, k := range keys {
				next = append(next, k+"\x00"+fmt.Sprint(v))
			}
		}
		keys = next
	}
	return keys
}

// lookup returns the values at a path; a missing one is nil, which MongoDB indexes as well.
func lookup(v any, path []string) []any {
	if list, ok := v.([]any); ok {
		var out []any
		for _, e := range list {
			out = append(out, lookup(e, path)...)
		}
		return out
	}
	if len(path) == 0 {
		return []any{v}
	}
	if doc, ok := v.(map[string]any); ok {
		return lookup(doc[path[0]], path[1:])
	}
	return []any{nil}
}

func (b *builder) isUnique(path string) bool {
	return slices.ContainsFunc(b.m.Uniques, func(u []string) bool { return slices.Contains(u, path) })
}

// object makes the fields at prefix. The ones that repeat another field come at the end.
func (b *builder) object(fields []field, prefix string) map[string]any {
	doc := map[string]any{}
	for i := range fields {
		f := &fields[i]
		path := prefix + f.Name
		if !b.isUnique(path) && b.v.leaves(f) {
			continue
		}
		if v := b.value(f, path); v != nil {
			doc[f.Name] = v
		}
	}
	if _, ok := doc["coordinates"]; ok && has(fields, "type") {
		doc["type"] = "Point"
	}
	if made, ok := doc["createdAt"]; ok && doc["updatedAt"] != nil {
		doc["updatedAt"] = made
	}
	if text := firstText(doc, "title", "name"); text != "" && doc["slug"] != nil {
		doc["slug"] = slug(text)
		if b.distinct {
			doc["slug"] = fmt.Sprintf("%s-%d", slug(text), b.row+1)
		}
	}
	return doc
}

func has(fields []field, name string) bool {
	return slices.ContainsFunc(fields, func(f field) bool { return f.Name == name })
}

func firstText(doc map[string]any, names ...string) string {
	for _, n := range names {
		if s, ok := doc[n].(string); ok && s != "" {
			return s
		}
	}
	return ""
}

// value makes the value of a field; nil leaves it out.
func (b *builder) value(f *field, path string) any {
	switch {
	case f.Ref != "":
		return b.reference(f)
	case f.Kind == kindObject:
		return b.object(f.Fields, path+".")
	case f.Kind == kindArray:
		return b.list(f, path)
	}
	v := b.v.scalar(f, b.row)
	if b.distinct && len(f.Enum) == 0 && b.isUnique(path) {
		return distinct(v, b.row)
	}
	return v
}

// reference points to a document of the other model. A document that points to its own model takes an earlier one, and
// the first of them none.
func (b *builder) reference(f *field) any {
	ids := b.g.ids[f.Ref]
	if f.Ref == b.m.Name {
		ids = ids[:b.row]
	}
	switch {
	case len(ids) > 0:
		return ids[b.v.IntN(len(ids))]
	case !f.Required:
		return nil
	case f.Ref == b.m.Name:
		return b.g.ids[f.Ref][b.row]
	}
	return b.v.identifier(f, b.row)
}

// list makes the elements of an array, without repeated ones.
func (b *builder) list(f *field, path string) any {
	if len(f.Of.Fields) == 0 && f.Of.Ref == "" && f.Of.Kind == "mixed" {
		return nil
	}
	if f.Name == "coordinates" && f.Of.Kind == kindNumber {
		return b.v.coordinates()
	}
	out := []any{}
	seen := map[string]bool{}
	for range 1 + b.v.IntN(maxItems) {
		v := b.value(f.Of, path)
		if key := fmt.Sprint(v); v != nil && !seen[key] {
			seen[key] = true
			out = append(out, v)
		}
	}
	return out
}
