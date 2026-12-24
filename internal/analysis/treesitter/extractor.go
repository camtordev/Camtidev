package treesitter

import (
	"context"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"

	ts "github.com/tree-sitter/go-tree-sitter"

	"github.com/camtordev/bunji/internal/analysis"
	"github.com/camtordev/bunji/internal/analysis/adapter"
)

// maxFile caps the size of a file that is read; a larger one is reported as not parsed.
const maxFile = 2 << 20

// skipDirs are never read: dependencies and build output.
var skipDirs = []string{".git", "node_modules", "vendor", "dist", "build", "target", ".next", ".bunji", "__pycache__"}

// compiled is an adapter with its queries ready to run.
type compiled struct {
	adapter adapter.Adapter
	lang    *ts.Language
	queries []compiledQuery
}

// compiledQuery is a query with the one that finds its regions, nil when it reads the whole file.
type compiledQuery struct {
	main, within *ts.Query
}

// Extractor is the analysis.Extractor backed by tree-sitter and declarative adapters.
type Extractor struct {
	adapters []compiled
	logger   *slog.Logger
}

var _ analysis.Extractor = (*Extractor)(nil)

// New compiles the queries of the adapters. An adapter with an unknown language or a query that does not compile is
// left out and reported; the others work (CA-ANA-06.2). The logger may be nil.
func New(adapters []adapter.Adapter, logger *slog.Logger) (*Extractor, []adapter.LoadError) {
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	langs := grammars()
	e := &Extractor{logger: logger}
	var problems []adapter.LoadError
	for _, a := range adapters {
		c, err := compile(a, langs)
		if err != nil {
			problems = append(problems, *err)
			continue
		}
		e.adapters = append(e.adapters, c)
	}
	return e, problems
}

func compile(a adapter.Adapter, langs map[string]*ts.Language) (compiled, *adapter.LoadError) {
	lang, ok := langs[a.Language]
	if !ok {
		return compiled{}, &adapter.LoadError{File: path.Join(a.ID, adapter.FileName),
			Reason: fmt.Sprintf("language %q is not compiled into bunji", a.Language)}
	}
	c := compiled{adapter: a, lang: lang}
	cache := map[string]*ts.Query{}
	for _, q := range a.Queries {
		var query compiledQuery
		var err *adapter.LoadError
		if query.main, err = compileQuery(lang, cache, path.Join(a.ID, q.File), q.Source); err != nil {
			return compiled{}, err
		}
		if w := q.Within; w != nil {
			if query.within, err = compileQuery(lang, cache, path.Join(a.ID, w.File), w.Source); err != nil {
				return compiled{}, err
			}
		}
		c.queries = append(c.queries, query)
	}
	return c, nil
}

// compileQuery compiles a query file once: several queries of an adapter may name the same one.
func compileQuery(lang *ts.Language, cache map[string]*ts.Query, file, source string) (*ts.Query, *adapter.LoadError) {
	key := file + "\x00" + source
	if query, ok := cache[key]; ok {
		return query, nil
	}
	query, err := ts.NewQuery(lang, source)
	if err != nil {
		return nil, &adapter.LoadError{
			File: file, Line: int(err.Row) + 1, Column: int(err.Column) + 1, Reason: err.Message,
		}
	}
	cache[key] = query
	return query, nil
}

// Extract applies the adapters of every component of the stack to its files.
func (e *Extractor) Extract(ctx context.Context, dir string, stack analysis.StackReport) (analysis.Extraction, error) {
	out := analysis.Extraction{Facts: []analysis.Fact{}, Unparsed: []analysis.Unparsed{}}
	seen := map[string]bool{}
	for _, comp := range stack.Components {
		for _, c := range e.adapters {
			if !slices.Contains(c.adapter.Frameworks, comp.Framework) {
				continue
			}
			if err := e.extractComponent(ctx, dir, comp, c, seen, &out); err != nil {
				return analysis.Extraction{}, err
			}
		}
	}
	sort.SliceStable(out.Facts, func(i, j int) bool { return less(out.Facts[i], out.Facts[j]) })
	out.Facts = slices.CompactFunc(out.Facts, func(a, b analysis.Fact) bool { return !less(a, b) && !less(b, a) })
	sort.Slice(out.Unparsed, func(i, j int) bool { return out.Unparsed[i].File < out.Unparsed[j].File })
	return out, nil
}

func less(a, b analysis.Fact) bool {
	ka := a.Subject + "\x00" + a.Predicate + "\x00" + a.Value + "\x00" + a.Evidence[0].Ref
	kb := b.Subject + "\x00" + b.Predicate + "\x00" + b.Value + "\x00" + b.Evidence[0].Ref
	return ka < kb
}

// extractComponent reads the files of one component that some query of the adapter names.
func (e *Extractor) extractComponent(ctx context.Context, dir string, comp analysis.Component, c compiled,
	seen map[string]bool, out *analysis.Extraction) error {
	root := filepath.Join(dir, filepath.FromSlash(comp.Path))
	return filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if cerr := ctx.Err(); cerr != nil {
			return fmt.Errorf("treesitter: %w", cerr)
		}
		if d.IsDir() {
			if p != root && slices.Contains(skipDirs, d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		inComp, _ := filepath.Rel(root, p)
		inProject, _ := filepath.Rel(dir, p)
		var which []int
		for i, q := range c.adapter.Queries {
			if matchesAny(q.AppliesTo, filepath.ToSlash(inComp)) {
				which = append(which, i)
			}
		}
		if len(which) == 0 {
			return nil
		}
		e.readFile(p, filepath.ToSlash(inProject), c, which, seen, out)
		return nil
	})
}

func matchesAny(patterns []string, name string) bool {
	return slices.ContainsFunc(patterns, func(p string) bool { return matchGlob(p, name) })
}

// readFile parses one file and runs the queries that name it. A file that cannot be read or parsed is reported.
func (e *Extractor) readFile(p, rel string, c compiled, which []int, seen map[string]bool, out *analysis.Extraction) {
	key := c.adapter.ID + "\x00" + rel
	if seen[key] {
		return
	}
	seen[key] = true
	src, err := readCapped(p)
	if err != nil {
		out.Unparsed = append(out.Unparsed, analysis.Unparsed{File: rel, Reason: err.Error()})
		return
	}
	tree, err := parse(c.lang, src)
	if err != nil {
		out.Unparsed = append(out.Unparsed, analysis.Unparsed{File: rel, Reason: err.Error()})
		return
	}
	defer tree.Close()
	root := tree.RootNode()
	if line := firstError(root); line > 0 {
		reason := fmt.Sprintf("syntax error at line %d", line)
		out.Unparsed = append(out.Unparsed, analysis.Unparsed{File: rel, Reason: reason})
		e.logger.Warn("file not parsed", "file", rel, "line", line)
		return
	}
	f := newFile(rel, src)
	for _, i := range which {
		out.Facts = append(out.Facts, run(f, c.adapter, c.adapter.Queries[i], c.queries[i], root)...)
	}
}

func readCapped(p string) ([]byte, error) {
	info, err := os.Stat(p)
	if err != nil {
		return nil, fmt.Errorf("stat: %w", err)
	}
	if info.Size() > maxFile {
		return nil, fmt.Errorf("file is larger than %d bytes", maxFile)
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return nil, fmt.Errorf("read: %w", err)
	}
	return data, nil
}
