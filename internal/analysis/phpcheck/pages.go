package phpcheck

import (
	"path"
	"regexp"

	"github.com/camtordev/bunji/internal/analysis/codefile"
	"github.com/camtordev/bunji/internal/model"
)

// wholeDocument matches the start of an HTML document, which an answer to a script or a part of a page does not have.
var wholeDocument = regexp.MustCompile(`(?i)<!doctype\s+html|<html\b|<body\b`)

// pages returns a route for each script that gives a page: a whole document, by itself or with the files that it
// includes, that is no part of another one. Without a framework nobody lists the routes, and a page that needs an order
// or a payment to be linked was never known (simple-e-commerce-website-with-php-mysqli).
func pages(files []*codefile.File, l *library, component string) []model.Claim {
	document, part := map[string]bool{}, map[string]bool{}
	for _, f := range files {
		document[f.Rel] = wholeDocument.Match(f.Src)
		for _, spec := range l.includes[f.Rel] {
			part[path.Base(spec)] = true
		}
	}
	var out []model.Claim
	for _, f := range files {
		if part[path.Base(f.Rel)] || path.Base(f.Rel) == "index.php" { // the index is the folder itself
			continue
		}
		whole := false
		for _, rel := range l.reach(f.Rel) {
			whole = whole || document[rel]
		}
		if whole {
			route := routeOf(f.Rel, component)
			out = append(out, claim("route:GET "+route, "route", path.Base(f.Rel), rule{file: f, line: 1}))
		}
	}
	return out
}
