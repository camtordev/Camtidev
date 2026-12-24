package ginguard

import (
	"context"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/camtordev/bunji/internal/analysis/codefile"
	"github.com/camtordev/bunji/internal/model"
)

// Predicate is the predicate of the claims: one check that a route has.
const Predicate = "route.middleware"

// guard is a middleware that protects the routes registered after it.
type guard struct {
	name string
	at   place
}

// place is a line of a file.
type place struct {
	file *codefile.File
	line int
}

// route is a route that the program registers, with its guards.
type route struct {
	method, uri string
	guards      []guard
	at          place
}

// key joins the routes that are one page: Gin registers "/user" and "/user/" apart.
func (r route) key() string { return r.method + " " + strings.TrimSuffix(r.uri, "/") }

// Scan returns a claim for each guard of each route of the Gin application at component, a path relative to dir, the
// root of the project. It never writes to dir; a file that does not parse is skipped.
func Scan(ctx context.Context, dir, component string) ([]model.Claim, error) {
	files, err := codefile.Load(ctx, dir, filepath.Join(dir, filepath.FromSlash(component)), func(name string) bool {
		return name == "go.mod" || strings.HasSuffix(name, ".go") && !strings.HasSuffix(name, "_test.go")
	})
	if err != nil {
		return nil, err
	}
	it := &interp{prog: newProgram(files), done: map[any]bool{}, running: map[any]bool{}}
	it.start()
	return claims(it.routes), nil
}

// claims turns the routes into claims. A route registered twice, by two programs of the project or with and without the
// final slash, keeps only the guards that it has every time.
func claims(routes []route) []model.Claim {
	always := map[string][]string{}
	for _, r := range routes {
		names := []string{}
		for _, g := range r.guards {
			names = append(names, g.name)
		}
		if before, ok := always[r.key()]; ok {
			names = slices.DeleteFunc(names, func(n string) bool { return !slices.Contains(before, n) })
		}
		always[r.key()] = names
	}
	seen := map[string]bool{}
	var out []model.Claim
	for _, r := range routes {
		for _, g := range r.guards {
			subject := "route:" + r.method + " " + r.uri
			if seen[subject+"\x00"+g.name] || !slices.Contains(always[r.key()], g.name) {
				continue
			}
			seen[subject+"\x00"+g.name] = true
			out = append(out, model.Claim{Subject: subject, Predicate: Predicate, Value: g.name,
				Origin:   model.OriginStatic,
				Evidence: []model.Evidence{r.at.file.Evidence(r.at.line), g.at.file.Evidence(g.at.line)}})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Subject < out[j].Subject })
	return out
}
