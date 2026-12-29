package schemacheck

import (
	"cmp"
	"context"
	"fmt"
	"path"
	"path/filepath"
	"regexp"
	"slices"

	ts "github.com/tree-sitter/go-tree-sitter"
	typescript "github.com/tree-sitter/tree-sitter-typescript/bindings/go"

	"github.com/camtordev/bunji/internal/analysis/codefile"
	"github.com/camtordev/bunji/internal/model"
)

var (
	scripts = []string{".ts", ".tsx", ".js", ".jsx", ".mjs"}
	notCode = regexp.MustCompile(`(^|/)(public|coverage|tests?|__tests__|e2e|cypress)/|` +
		`\.(test|spec|min|d|stories)\.\w+$`)
	// library matches the import of one of the libraries: its name in the file, or what is taken from it by name.
	library = regexp.MustCompile(`import\s+(?:\*\s+as\s+)?(\w+)?\s*,?\s*(?:\{([^}]*)\})?\s*from\s*` +
		`['"](?:yup|zod|joi)[^'"]*['"]|` +
		`(?:const|let|var)\s+(?:\{([^}]*)\}|(\w+))\s*=\s*require\(\s*['"](?:yup|zod|joi|@hapi/joi)['"]`)
)

// Page is a page of the application, with the file that draws it.
type Page struct{ Route, File string }

// Scan returns the rules of the schemas of the component at root, a folder of dir, and the ones that each page uses. It
// never writes to dir.
func Scan(ctx context.Context, dir, root string, pages []Page) ([]model.Claim, error) {
	files, err := codefile.Load(ctx, dir, filepath.Join(dir, filepath.FromSlash(root)), func(name string) bool {
		return slices.Contains(scripts, path.Ext(name))
	})
	if err != nil {
		return nil, fmt.Errorf("schemacheck: %w", err)
	}
	files = slices.DeleteFunc(files, func(f *codefile.File) bool { return notCode.MatchString(f.Rel) })
	p := ts.NewParser()
	defer p.Close()
	if err := p.SetLanguage(ts.NewLanguage(typescript.LanguageTSX())); err != nil {
		return nil, fmt.Errorf("schemacheck: set language: %w", err)
	}
	var claims []model.Claim
	var readers []*reader
	scopes := map[string][]string{} // file -> its schemas
	for _, f := range files {
		name, taken := libraryName(string(f.Src))
		if name == "" && len(taken) == 0 {
			continue
		}
		tree := p.Parse(f.Src, nil)
		if tree == nil {
			continue
		}
		r := reader{file: f, library: name, taken: taken}
		r.read(tree.RootNode())
		tree.Close()
		readers = append(readers, &r)
	}
	if len(readers) == 0 {
		return nil, nil
	}
	tellApart(readers)
	for _, r := range readers {
		claims, scopes[r.file.Rel] = append(claims, r.claims...), r.scopes
	}
	g := newGraph(files)
	for _, page := range pages {
		for _, file := range g.reach(page.File) {
			for _, scope := range scopes[file] {
				claims = append(claims, model.Claim{Subject: "route:GET " + page.Route, Predicate: "route.form",
					Value: scope, Origin: model.OriginStatic,
					Evidence: []model.Evidence{g.files[page.File].Evidence(1)}})
			}
		}
	}
	return claims, nil
}

// libraryName returns the name that a file gives to the library of schemas, and what it takes from it by name; "" and
// nothing when it uses none. The name of zod is one of the things that it gives.
func libraryName(src string) (name string, taken []string) {
	for _, m := range library.FindAllStringSubmatch(src, -1) {
		name = cmp.Or(name, m[1], m[4])
		taken = append(taken, word.FindAllString(m[2]+" "+m[3], -1)...)
	}
	if name == "" && slices.Contains(taken, "z") {
		name = "z"
	}
	return name, taken
}
