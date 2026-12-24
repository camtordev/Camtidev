package llmextract

import (
	"io/fs"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/camtordev/bunji/internal/analysis"
)

var (
	skipDirs   = []string{".git", "node_modules", "vendor", "target", "build", "dist", "venv", ".venv", "__pycache__"}
	sourceExts = []string{
		".rb", ".py", ".go", ".js", ".jsx", ".ts", ".tsx", ".php", ".java", ".kt", ".cs", ".rs", ".ex",
	}
	viewExts = []string{".erb", ".html", ".htm", ".jinja", ".j2", ".twig", ".vue", ".svelte", ".ejs", ".hbs"}
	relevant = regexp.MustCompile(`(?i)(^|[/_.-])(app|main|server|index|routes?|router|urls|views?|controllers?|` +
		`handlers?|forms?|api|endpoints?)([/_.-]|$)`)
	testPattern = regexp.MustCompile(`(?i)(^|/)(tests?|spec|__tests__)(/|$)|(_test|_spec|\.test|\.spec)\.[a-z]+$`)
)

// candidates returns, in alphabetical order, the relevant files of the components that no adapter covers: routes,
// controllers, views and forms (CA-ANA-05.1). Paths are relative to the project root.
func candidates(dir string, comps []analysis.Component, covered func(string) bool) ([]string, error) {
	var out []string
	for _, c := range comps {
		if covered(c.Framework) {
			continue
		}
		files, err := walkRelevant(dir, c.Path)
		if err != nil {
			return nil, err
		}
		out = append(out, files...)
	}
	slices.Sort(out)
	return slices.Compact(out), nil
}

// walkRelevant lists the relevant files under the component folder, relative to the project root.
func walkRelevant(dir, comp string) ([]string, error) {
	base := filepath.Join(dir, filepath.FromSlash(comp))
	var out []string
	err := filepath.WalkDir(base, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if p != base && slices.Contains(skipDirs, d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		if rel = filepath.ToSlash(rel); d.Type().IsRegular() && isRelevant(rel) {
			out = append(out, rel)
		}
		return nil
	})
	return out, err
}

// served matches the files that the application only sends to the browser: libraries, their demos and their languages.
// In a project whose folder is called main_app every one of them had a relevant name, and the analysis of a small
// application made 1,800 calls.
var served = regexp.MustCompile(`(?i)(^|/)(static|staticfiles|public|wwwroot|bower_components|` +
	`assets/(plugins|vendors?|libs?))/.*\.(m?js|html?|ts)$|\.min\.m?js$`)

func isRelevant(rel string) bool {
	ext := strings.ToLower(path.Ext(rel))
	if testPattern.MatchString(rel) || served.MatchString(rel) {
		return false
	}
	if slices.Contains(viewExts, ext) {
		return true
	}
	return slices.Contains(sourceExts, ext) && relevant.MatchString(rel)
}
