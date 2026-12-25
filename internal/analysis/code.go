package analysis

import (
	"context"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/camtordev/bunji/internal/analysis/filepages"
	"github.com/camtordev/bunji/internal/analysis/ginguard"
	"github.com/camtordev/bunji/internal/analysis/jscheck"
	"github.com/camtordev/bunji/internal/analysis/phpcheck"
	"github.com/camtordev/bunji/internal/analysis/schemacheck"
	"github.com/camtordev/bunji/internal/analysis/springcode"
	"github.com/camtordev/bunji/internal/model"
)

// Frameworks whose code is read as a whole.
const (
	frameworkGin     = "gin"
	frameworkSpring  = "spring"
	frameworkExpress = "express"
	frameworkNext    = "next"
)

// codeFacts returns what no single file says, so that the declarative adapters cannot: which checks each route of a
// Gin or Spring application passes, the pages of a Next.js one, and the rules that a Spring or Express one or a page
// of plain PHP checks by hand. known are the facts found so far, whose routes already have their full path; mounts
// gives it to the routes read here.
func codeFacts(ctx context.Context, dir string, stack StackReport, known []Fact, mounts Prefixer) ([]Fact, error) {
	var facts []Fact
	for _, c := range stack.Components {
		var found []model.Claim
		var err error
		switch {
		case c.Language == "php" && c.Framework == FrameworkUnknown:
			found, err = phpcheck.Scan(ctx, dir, c.Path)
		case usesExpress(dir, c):
			if found, err = jscheck.Scan(ctx, dir, c.Path); err != nil {
				return nil, err
			}
			mounted, _ := WithMounts(factsOf(found), mounts)
			facts, found = append(facts, mounted...), nil
		case c.Framework == frameworkNext:
			found, err = nextFacts(ctx, dir, c.Path)
		case c.Framework == frameworkGin:
			found, err = ginguard.Scan(ctx, dir, c.Path)
		case c.Framework == frameworkSpring:
			constants, cerr := springcode.Constants(ctx, dir, c.Path)
			if cerr != nil {
				return nil, cerr
			}
			withConstants(known, constants)
			found, err = springcode.Scan(ctx, dir, c.Path, routesUnder(c.Path, known))
		}
		if err != nil {
			return nil, err
		}
		facts = append(facts, factsOf(found)...)
	}
	return facts, nil
}

// nextFacts returns the pages of a Next.js application and the rules of their forms.
func nextFacts(ctx context.Context, dir, component string) ([]model.Claim, error) {
	found, err := filepages.Next(ctx, dir, component)
	if err != nil {
		return nil, err
	}
	var pages []schemacheck.Page
	for _, c := range found {
		if file, _, ok := codeRef(c.Evidence); ok && c.Predicate == "route" {
			route := strings.TrimPrefix(c.Subject, RoutePrefix+"GET ")
			pages = append(pages, schemacheck.Page{Route: route, File: file})
		}
	}
	rules, err := schemacheck.Scan(ctx, dir, component, pages)
	return append(found, rules...), err
}

func factsOf(claims []model.Claim) []Fact {
	facts := make([]Fact, 0, len(claims))
	for _, c := range claims {
		facts = append(facts, Fact{Subject: c.Subject, Predicate: c.Predicate, Value: c.Value, Origin: c.Origin,
			Evidence: c.Evidence})
	}
	return facts
}

// expressDependency matches Express among the dependencies of a package.json.
var expressDependency = regexp.MustCompile(`"express"\s*:`)

// usesExpress reports whether a component is a server of Express, also when no rule says its framework.
func usesExpress(dir string, c Component) bool {
	if c.Language != "javascript" && c.Language != "typescript" || c.Kind != KindBackend {
		return false
	}
	if c.Framework != FrameworkUnknown {
		return c.Framework == frameworkExpress
	}
	manifest, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(c.Path), "package.json"))
	return err == nil && expressDependency.Match(manifest)
}

// routesUnder returns the routes that the facts declare in the files of a component.
func routesUnder(component string, facts []Fact) []springcode.Route {
	var out []springcode.Route
	for _, f := range facts {
		method, uri, ok := strings.Cut(strings.TrimPrefix(f.Subject, RoutePrefix), " ")
		file, line, found := codeRef(f.Evidence)
		if f.Predicate != "route" || !ok || !found ||
			component != "." && !strings.HasPrefix(file, component+"/") {
			continue
		}
		out = append(out, springcode.Route{Method: method, URI: uri, File: file, Line: line})
	}
	return out
}

// constantName matches the name of a constant where a rule has its limit: "FredbetConstants.USERNAME_MAX_LENGTH".
var constantName = regexp.MustCompile(`^(?:\w+\.)*([A-Z]\w*\.)?[A-Z][A-Z0-9_]+$`)

// withConstants writes in the rules of facts the value of the constants that they name.
func withConstants(facts []Fact, constants map[string]string) {
	for i, f := range facts {
		if !strings.HasPrefix(f.Predicate, rulePrefix) || !constantName.MatchString(f.Value) {
			continue
		}
		parts := strings.Split(f.Value, ".")
		name := parts[len(parts)-1]
		class := ""
		if len(parts) > 1 {
			class = parts[len(parts)-2]
		} else if file, _, ok := codeRef(f.Evidence); ok {
			class = strings.TrimSuffix(path.Base(file), path.Ext(file))
		}
		if value, ok := constants[class+"."+name]; ok {
			facts[i].Value = value
		}
	}
}
