package springcode

import (
	"context"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/camtordev/bunji/internal/analysis/codefile"
	"github.com/camtordev/bunji/internal/model"
)

// guardPredicate is the predicate of a check that a route has.
const guardPredicate = "route.middleware"

// Route is a route of the application, with its full path and the line of its method.
type Route struct {
	Method, URI string
	File        string
	Line        int
}

// Scan returns the guards of the routes and the rules that the code checks by hand, for the Spring application at
// component, a path relative to dir, the root of the project. It never writes to dir.
func Scan(ctx context.Context, dir, component string, routes []Route) ([]model.Claim, error) {
	files, err := codefile.Load(ctx, dir, filepath.Join(dir, filepath.FromSlash(component)), func(name string) bool {
		return strings.HasSuffix(name, ".java")
	})
	if err != nil {
		return nil, err
	}
	var main []*codefile.File
	for _, f := range files {
		if !strings.Contains("/"+f.Rel, "/src/test/") {
			main = append(main, f)
		}
	}
	parsed, err := parse(main)
	defer func() {
		for _, f := range parsed {
			f.tree.Close()
		}
	}()
	if err != nil {
		return nil, err
	}
	p := newProject(parsed)
	return append(p.guards(routes), p.checks()...), nil
}

// guards joins what the filter chain and the annotations ask for each route: a request passes both.
func (p *project) guards(routes []Route) []model.Claim {
	all, ignored := p.chains()
	methods := p.annotatedMethods()
	var out claimSet
	for _, r := range routes {
		subject := "route:" + r.Method + " " + r.URI
		who, at := decision(all, ignored, r.Method, r.URI)
		for _, g := range who.guards {
			out.add(subject, guardPredicate, g, at)
		}
		for _, family := range []string{"prePost", "secured", "jsr250"} {
			a := methods[r.File+":"+strconv.Itoa(r.Line)][family]
			for _, g := range a.who.guards {
				out.add(subject, guardPredicate, g, a.evidence)
			}
		}
	}
	return out.sorted()
}

// claimSet are claims without repetition.
type claimSet struct {
	seen map[string]bool
	list []model.Claim
}

func (s *claimSet) add(subject, predicate, value string, at model.Evidence) {
	key := subject + "\x00" + predicate + "\x00" + value
	if s.seen[key] {
		return
	}
	if s.seen == nil {
		s.seen = map[string]bool{}
	}
	s.seen[key] = true
	s.list = append(s.list, model.Claim{Subject: subject, Predicate: predicate, Value: value,
		Origin: model.OriginStatic, Evidence: []model.Evidence{at}})
}

func (s *claimSet) sorted() []model.Claim {
	sort.SliceStable(s.list, func(i, j int) bool { return s.list[i].Subject < s.list[j].Subject })
	return s.list
}
