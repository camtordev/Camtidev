package analysis

import (
	"context"
	"path"
	"regexp"
	"strings"

	"github.com/camtordev/bunji/internal/analysis/ginguard"
	"github.com/camtordev/bunji/internal/analysis/phpcheck"
	"github.com/camtordev/bunji/internal/analysis/springcode"
	"github.com/camtordev/bunji/internal/model"
)

// Frameworks whose code is read as a whole.
const (
	frameworkGin    = "gin"
	frameworkSpring = "spring"
)

// codeFacts returns what no single file says, so that the declarative adapters cannot: which checks each route of a Gin
// or Spring application passes, and the rules that a Spring one or a page of plain PHP checks by hand. known are the
// facts found so far, whose routes already have their full path.
func codeFacts(ctx context.Context, dir string, stack StackReport, known []Fact) ([]Fact, error) {
	var claims []model.Claim
	for _, c := range stack.Components {
		var found []model.Claim
		var err error
		switch {
		case c.Language == "php" && c.Framework == FrameworkUnknown:
			found, err = phpcheck.Scan(ctx, dir, c.Path)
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
		claims = append(claims, found...)
	}
	facts := make([]Fact, 0, len(claims))
	for _, c := range claims {
		facts = append(facts, Fact{Subject: c.Subject, Predicate: c.Predicate, Value: c.Value, Origin: c.Origin,
			Evidence: c.Evidence})
	}
	return facts, nil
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
