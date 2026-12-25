package documents

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/camtordev/bunji/internal/seed/synth"
)

//go:embed models.cjs
var modelsScript string

//go:embed client.cjs
var clientScript string

// ErrScript is returned when the models could not be read or the documents could not be added.
var ErrScript = errors.New("documents: script failed")

// Reasons of a skipped collection, besides the ones of package synth.
const (
	ReasonExpires = "documents expire"
	ReasonView    = "view"
)

// marker starts the line with the answer of models.cjs: the application may print as well.
const marker = "bunji-mongoose:"

// maxErrors is how many files that did not load a report names, and maxPayload the bytes of documents that travel in
// one variable, whose limit in Linux is 128 KiB.
const (
	maxErrors  = 5
	maxPayload = 90 << 10
)

// Runner runs a script with Node in the container of the application, with the extra variables env, and returns what it
// prints.
type Runner interface {
	Node(ctx context.Context, env map[string]string, script string) (string, error)
}

// Config configures Run.
type Config struct {
	Runner Runner
	// Seed makes the documents reproducible.
	Seed int64
	// Lang is the language of the texts.
	Lang string
	// Rows is the number of documents per collection (0 is synth.DefaultRows) and RowsByTable overrides it by the name
	// of the collection.
	Rows        int
	RowsByTable map[string]int
	// Users are the test users, with their passwords as the application keeps them.
	Users []synth.User
	// Made is called with the login of each one that got a document.
	Made func(login string)
}

// batch is the documents of one model that travel together. Before is how many the collection must have then.
type batch struct {
	Model  string           `json:"model"`
	Before int              `json:"before"`
	Docs   []map[string]any `json:"docs"`

	collection string
	size       int
}

// answer is what models.cjs prints after adding documents, one result per batch.
type answer struct {
	Error   string `json:"error"`
	Results []struct {
		Inserted int      `json:"inserted"`
		Error    string   `json:"error"`
		Rejected []string `json:"rejected"`
	} `json:"results"`
}

// Run fills the empty collections of the models of the application. The report is never nil.
func Run(ctx context.Context, cfg Config) (*synth.Report, error) {
	rep := &synth.Report{}
	var d description
	if err := call(ctx, cfg.Runner, map[string]string{"BUNJI_STEP": "describe"}, &d); err != nil {
		return rep, err
	}
	if d.Error != "" {
		return rep, fmt.Errorf("%w: %s", ErrScript, d.Error)
	}
	for i, e := range d.Errors {
		if i == maxErrors {
			rep.Warnings = append(rep.Warnings, fmt.Sprintf("%d more files did not load", len(d.Errors)-i))
			break
		}
		rep.Warnings = append(rep.Warnings, "model file not loaded: "+e)
	}
	g := newGenerator(cfg, d, rep)
	batches, err := split(g.run(order(d.Models)))
	if err != nil {
		return rep, err
	}
	if err := insert(ctx, cfg.Runner, batches, rep); err != nil {
		return rep, err
	}
	for _, u := range cfg.Users {
		if g.made[u.Login] && cfg.Made != nil {
			cfg.Made(u.Login)
		}
	}
	return rep, nil
}

// call runs models.cjs and decodes its answer.
func call(ctx context.Context, r Runner, env map[string]string, into any) error {
	env["BUNJI_CLIENT"] = clientScript
	out, err := r.Node(ctx, env, modelsScript)
	at := strings.LastIndex(out, "\n"+marker)
	if at < 0 {
		if err == nil {
			err = errors.New("it printed no answer")
		}
		return fmt.Errorf("%w: %w", ErrScript, err)
	}
	line, _, _ := strings.Cut(out[at+1+len(marker):], "\n")
	if err := json.Unmarshal([]byte(line), into); err != nil {
		return fmt.Errorf("%w: answer: %w", ErrScript, err)
	}
	return nil
}

// split divides the documents of each model into batches that fit in a variable.
func split(sets []batch) ([]batch, error) {
	var out []batch
	for _, s := range sets {
		cur := batch{Model: s.Model, collection: s.collection}
		for _, doc := range s.Docs {
			data, err := json.Marshal(doc)
			if err != nil {
				return nil, fmt.Errorf("documents: encode %s: %w", s.Model, err)
			}
			if cur.size+len(data) > maxPayload && len(cur.Docs) > 0 {
				out = append(out, cur)
				cur = batch{Model: s.Model, collection: s.collection}
			}
			cur.Docs = append(cur.Docs, doc)
			cur.size += len(data) + 1
		}
		if len(cur.Docs) > 0 {
			out = append(out, cur)
		}
	}
	return out, nil
}

// insert sends the batches, as many as fit in each run of the script, and completes the report.
func insert(ctx context.Context, r Runner, batches []batch, rep *synth.Report) error {
	t := tally{count: map[string]int{}, noted: map[string]bool{}, rep: rep}
	defer t.report()
	for len(batches) > 0 {
		n, size := 0, 0
		planned := map[string]int{}
		for n < len(batches) && (n == 0 || size+batches[n].size <= maxPayload) {
			b := &batches[n]
			b.Before = t.count[b.collection] + planned[b.collection]
			// A second batch of the same collection waits until it is known how many of the first one got in.
			if planned[b.collection] > 0 {
				break
			}
			planned[b.collection] = len(b.Docs)
			size += b.size
			n++
		}
		if err := t.send(ctx, r, batches[:n]); err != nil {
			return err
		}
		batches = batches[n:]
	}
	return nil
}

// tally counts the documents that got in.
type tally struct {
	count map[string]int
	noted map[string]bool
	rep   *synth.Report
}

func (t *tally) send(ctx context.Context, r Runner, group []batch) error {
	data, err := json.Marshal(group)
	if err != nil {
		return fmt.Errorf("documents: encode: %w", err)
	}
	var a answer
	if err := call(ctx, r, map[string]string{"BUNJI_STEP": "insert", "BUNJI_DATA": string(data)}, &a); err != nil {
		return err
	}
	if a.Error != "" || len(a.Results) != len(group) {
		return fmt.Errorf("%w: %s", ErrScript, a.Error)
	}
	for i, res := range a.Results {
		b := group[i]
		t.count[b.collection] += res.Inserted
		if res.Error != "" {
			t.rep.Warnings = append(t.rep.Warnings, fmt.Sprintf("%s got %d of %d documents: %s", b.collection,
				res.Inserted, len(b.Docs), res.Error))
		}
		if len(res.Rejected) > 0 && !t.noted[b.Model] {
			t.noted[b.Model] = true
			t.rep.Warnings = append(t.rep.Warnings, fmt.Sprintf("the validators of %s do not accept the values of %s",
				b.Model, strings.Join(res.Rejected, ", ")))
		}
	}
	return nil
}

// report writes how many documents each collection got.
func (t *tally) report() {
	for i := range t.rep.Tables {
		if tb := &t.rep.Tables[i]; !tb.Skipped {
			tb.Rows = t.count[tb.Name]
		}
	}
}
