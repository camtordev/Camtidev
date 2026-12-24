package documents_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/seed/documents"
	"github.com/camtordev/bunji/internal/seed/synth"
)

type doc = map[string]any

// fakeNode answers with a description and accepts every document; the application prints around the answers.
type fakeNode struct {
	description string
	fail        error
	calls       int
	docs        map[string][]doc
	befores     []int
	order       []string
}

func (f *fakeNode) Node(_ context.Context, env map[string]string, script string) (string, error) {
	f.calls++
	if f.fail != nil {
		return "sh: node: not found", f.fail
	}
	if script == "" || env["BUNJI_CLIENT"] == "" {
		return "", errors.New("no script")
	}
	if env["BUNJI_STEP"] == "describe" {
		return "app log\n\nbunji-mongoose:" + strings.ReplaceAll(f.description, "\n", "") + "\nbye\n", nil
	}
	var sets []struct {
		Model  string
		Before int
		Docs   []doc
	}
	if err := json.Unmarshal([]byte(env["BUNJI_DATA"]), &sets); err != nil {
		return "", err
	}
	results := make([]string, 0, len(sets))
	for _, s := range sets {
		if f.docs == nil {
			f.docs = map[string][]doc{}
		}
		if len(f.docs[s.Model]) == 0 {
			f.order = append(f.order, s.Model)
		}
		f.docs[s.Model] = append(f.docs[s.Model], s.Docs...)
		f.befores = append(f.befores, s.Before)
		results = append(results, fmt.Sprintf(`{"inserted":%d}`, len(s.Docs)))
	}
	return "\nbunji-mongoose:{\"results\":[" + strings.Join(results, ",") + "]}\n", nil
}

const objectID = `{"name":"_id","kind":"objectid"}`

// shop has the child before its parent, a unique slug, limits of every kind and a list of objects.
const shop = `{"collections":{"products":[],"categories":[]},"errors":[],"models":[
 {"name":"Product","collection":"products","uniques":[["code"]],"fields":[` + objectID + `,
  {"name":"title","kind":"string","required":true,"maxLength":12},
  {"name":"code","kind":"string","required":true},
  {"name":"imagePath","kind":"string","required":true},
  {"name":"sku","kind":"string","required":true,"match":"^[A-Z]{3}\\d{2}$"},
  {"name":"odd","kind":"string","required":true,"match":"^(?=a)a","minLength":5},
  {"name":"kind","kind":"string","enum":["new","used"]},
  {"name":"price","kind":"number","required":true},
  {"name":"rating","kind":"number","min":2,"max":3},
  {"name":"available","kind":"bool","default":true},
  {"name":"deletedAt","kind":"date"},
  {"name":"createdAt","kind":"date","min":1767225600000},
  {"name":"updatedAt","kind":"date"},
  {"name":"cover","kind":"buffer","required":true},
  {"name":"extra","kind":"mixed"},
  {"name":"category","kind":"objectid","required":true,"ref":"Category"},
  {"name":"gone","kind":"objectid","ref":"Unknown"},
  {"name":"reviews","kind":"array","of":{"name":"reviews","kind":"object","fields":[
   {"name":"text","kind":"string","required":true},{"name":"stars","kind":"number"}]}}]},
 {"name":"Category","collection":"categories","uniques":[["slug"]],"fields":[` + objectID + `,
  {"name":"name","kind":"string","required":true},{"name":"slug","kind":"string"},
  {"name":"parent","kind":"objectid","ref":"Category"}]}]}`

func fill(t *testing.T, node *fakeNode, cfg documents.Config) *synth.Report {
	t.Helper()
	cfg.Runner = node
	rep, err := documents.Run(context.Background(), cfg)
	require.NoError(t, err)
	return rep
}

// CA-DAT-03.1 and CA-DAT-03.2: the documents respect the limits of the schema, their names give them their shape, and
// each reference points to a document, which is added first.
func TestDAT03_1_DocumentsRespectTheSchema(t *testing.T) {
	node := &fakeNode{description: shop}
	rep := fill(t, node, documents.Config{Seed: 3, Lang: "en"})

	assert.Equal(t, []string{"Category", "Product"}, node.order)
	assert.Equal(t, []synth.TableReport{{Name: "categories", Rows: 20}, {Name: "products", Rows: 20}}, rep.Tables)
	parents := map[any]bool{}
	for i, c := range node.docs["Category"] {
		assert.Regexp(t, `^[a-z0-9-]+$`, c["slug"])
		if i == 0 {
			assert.NotContains(t, c, "parent", "the first one has no earlier document to point to")
		} else {
			assert.True(t, parents[c["parent"]], "a parent is an earlier document")
		}
		parents[c["_id"]] = true
	}
	codes := map[any]bool{}
	for _, p := range node.docs["Product"] {
		codes[p["code"]] = true
		checkProduct(t, p)
		assert.True(t, parents[p["category"]])
	}
	assert.Len(t, codes, 20)
}

func checkProduct(t *testing.T, p doc) {
	t.Helper()
	assert.Regexp(t, `^[0-9a-f]{24}$`, p["_id"])
	assert.LessOrEqual(t, len(p["title"].(string)), 12)
	assert.True(t, strings.HasPrefix(p["imagePath"].(string), "data:image/png;base64,"), "no internet in the sandbox")
	assert.Regexp(t, regexp.MustCompile(`^[A-Z]{3}\d{2}$`), p["sku"])
	assert.GreaterOrEqual(t, len(p["odd"].(string)), 5, "a pattern Go cannot read does not stop anything")
	assert.Contains(t, []any{"new", "used"}, p["kind"])
	assert.Positive(t, p["price"])
	assert.Contains(t, []any{2.0, 3.0}, p["rating"])
	for _, absent := range []string{"available", "deletedAt", "extra", "gone"} {
		assert.NotContains(t, p, absent)
	}
	assert.GreaterOrEqual(t, p["createdAt"], "2026-01-01T00:00:00Z")
	assert.Equal(t, p["createdAt"], p["updatedAt"])
	png, err := base64.StdEncoding.DecodeString(p["cover"].(doc)["$buffer"].(string))
	require.NoError(t, err)
	assert.Equal(t, "\x89PNG", string(png[:4]))
	require.NotEmpty(t, p["reviews"])
	for _, r := range p["reviews"].([]any) {
		assert.NotEmpty(t, r.(doc)["text"])
		assert.LessOrEqual(t, r.(doc)["stars"], 5.0)
	}
}

// CA-DAT-03.3 and CA-DAT-03.4: a seed gives the same documents, another one others, and the texts are in the language.
func TestDAT03_3_SameSeedSameDocuments(t *testing.T) {
	run := func(seed int64, lang string) map[string][]doc {
		node := &fakeNode{description: shop}
		fill(t, node, documents.Config{Seed: seed, Lang: lang})
		return node.docs
	}
	assert.Equal(t, run(3, "en"), run(3, "en"))
	assert.NotEqual(t, run(3, "en"), run(4, "en"))
	assert.Regexp(t, `(?i)^(casa|río|camino|luz|mercado|puente|jardín|libro|montaña|ventana|plaza|norte)\b`,
		run(3, "es")["Category"][0]["name"])
}

// CA-DAT-03.5: the number of documents by collection is the configured one, in as many batches as they need; each one
// says how many the collection has by then.
func TestDAT03_5_DocumentsByCollection(t *testing.T) {
	node := &fakeNode{description: shop}
	rep := fill(t, node, documents.Config{Seed: 3, Lang: "en", Rows: 4, RowsByTable: map[string]int{"products": 300}})

	assert.Equal(t, []synth.TableReport{{Name: "categories", Rows: 4}, {Name: "products", Rows: 300}}, rep.Tables)
	assert.Len(t, node.docs["Product"], 300)
	assert.Greater(t, node.calls, 3, "the documents do not fit in one variable")
	assert.Equal(t, []int{0, 0}, node.befores[:2])
	assert.IsIncreasing(t, node.befores[1:])
}

// CA-DAT-02.1: a collection with data stays as it is, and the others point to its documents.
func TestDAT03_CollectionsWithDataAreNotTouched(t *testing.T) {
	node := &fakeNode{description: strings.Replace(shop, `"categories":[]`, `"categories":["mine"]`, 1)}
	rep := fill(t, node, documents.Config{Seed: 3, Lang: "en", Rows: 2})

	assert.Equal(t, []string{"Product"}, node.order)
	assert.Equal(t, "mine", node.docs["Product"][0]["category"])
	assert.Contains(t, rep.Tables, synth.TableReport{Name: "categories", Skipped: true, Reason: synth.ReasonHasRows})
}

// CA-DAT-03.1: two models that need each other are filled, and a unique pair or reference that runs out leaves fewer
// documents and a warning.
func TestDAT03_1_CyclesAndUniqueReferences(t *testing.T) {
	node := &fakeNode{description: `{"collections":{},"models":[
	 {"name":"A","collection":"as","uniques":[],"fields":[` + objectID + `,
	  {"name":"b","kind":"objectid","required":true,"ref":"B"}]},
	 {"name":"B","collection":"bs","uniques":[],"fields":[` + objectID + `,
	  {"name":"a","kind":"objectid","required":true,"ref":"A"}]},
	 {"name":"C","collection":"cs","uniques":[["a"]],"fields":[` + objectID + `,
	  {"name":"a","kind":"objectid","required":true,"ref":"A"}]},
	 {"name":"D","collection":"ds","expires":true,"uniques":[],"fields":[` + objectID + `]}]}`}
	rep := fill(t, node, documents.Config{Seed: 3, Lang: "en", Rows: 3, RowsByTable: map[string]int{"cs": 9}})

	ids := map[string]map[any]bool{"A": {}, "B": {}}
	for name := range ids {
		for _, d := range node.docs[name] {
			ids[name][d["_id"]] = true
		}
	}
	for i := range 3 {
		assert.True(t, ids["B"][node.docs["A"][i]["b"]])
		assert.True(t, ids["A"][node.docs["B"][i]["a"]])
	}
	assert.Len(t, node.docs["C"], 3)
	assert.Equal(t, []string{"cs has 3 of 9 documents: its unique values ran out"}, rep.Warnings)
	assert.Contains(t, rep.Tables, synth.TableReport{Name: "ds", Skipped: true, Reason: documents.ReasonExpires})
}

// A container without Node, a script that gives no answer and models that do not load are errors with their reason; the
// files that do not load are warnings.
func TestDAT03_ScriptFailures(t *testing.T) {
	_, err := documents.Run(context.Background(), documents.Config{Runner: &fakeNode{fail: errors.New("exit 127")}})
	require.ErrorIs(t, err, documents.ErrScript)
	assert.ErrorContains(t, err, "exit 127")

	_, err = documents.Run(context.Background(),
		documents.Config{Runner: &fakeNode{description: `{"error":"mongoose is not installed in /app"}`}})
	require.ErrorIs(t, err, documents.ErrScript)
	assert.ErrorContains(t, err, "mongoose is not installed")

	rep := fill(t, &fakeNode{description: `{"models":[],"errors":["a","b","c","d","e","f","g"]}`}, documents.Config{})
	require.Len(t, rep.Warnings, 6)
	assert.Equal(t, "model file not loaded: a", rep.Warnings[0])
	assert.Equal(t, "2 more files did not load", rep.Warnings[5])
}
