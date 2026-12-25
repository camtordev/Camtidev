package filepages

import (
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/camtordev/bunji/internal/analysis/codefile"
	"github.com/camtordev/bunji/internal/model"
)

var (
	// nextAuthGuard matches the middleware of NextAuth used as it comes: it only lets in who signed in. What another
	// one decides is in its code, so nothing is said of it.
	nextAuthGuard = regexp.MustCompile(`export\s*\{\s*default(?:\s+as\s+\w+)?\s*\}\s*from\s*` +
		`['"]next-auth/middleware['"]|` +
		`export\s+default\s+withAuth\(`)
	matcher = regexp.MustCompile(`\bmatcher\s*:\s*(\[[^\]]*\]|['"\x60][^'"\x60]+['"\x60])`)
	literal = regexp.MustCompile(`['"\x60]([^'"\x60]+)['"\x60]`)
	// below matches the end of a pattern that takes everything under an address.
	below = regexp.MustCompile(`/?(?::\w+\*|\(\.\*\))$`)
)

// guards returns which of the pages at routes the middleware of the application at root keeps for who signed in.
func guards(dir, root string, routes []string) []model.Claim {
	for _, name := range []string{"middleware.ts", "middleware.js", "src/middleware.ts", "src/middleware.js"} {
		rel := path.Join(root, name)
		src, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
		if err != nil {
			continue
		}
		at := nextAuthGuard.FindIndex(src)
		if at == nil {
			return nil
		}
		evidence := codefile.New(rel, src).Evidence(1 + strings.Count(string(src[:at[0]]), "\n"))
		var out []model.Claim
		for _, route := range routes {
			if guarded(string(src), route) {
				out = append(out, model.Claim{Subject: "route:GET " + route, Predicate: "route.middleware",
					Value: "auth", Origin: model.OriginStatic, Evidence: []model.Evidence{evidence}})
			}
		}
		return out
	}
	return nil
}

// guarded reports whether the patterns of a middleware take an address; without any, it takes them all.
func guarded(src, route string) bool {
	m := matcher.FindStringSubmatch(src)
	if m == nil {
		return true
	}
	for _, p := range literal.FindAllStringSubmatch(m[1], -1) {
		if strings.Contains(p[1], "(?!") {
			continue // the addresses that it leaves out are an expression
		}
		if start := below.ReplaceAllString(p[1], ""); start != p[1] {
			if route == start || strings.HasPrefix(route, start+"/") || start == "" {
				return true
			}
		} else if route == p[1] {
			return true
		}
	}
	return false
}
