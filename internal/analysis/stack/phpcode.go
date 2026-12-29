package stack

import (
	"cmp"
	"context"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/camtordev/bunji/internal/analysis"
)

// webRoots are the folders where a PHP project keeps the files of its server, the most usual first.
var webRoots = []string{"public", "public_html", "htdocs", "www", "web", "webroot", "src", "app"}

// phpTests are the folders whose PHP files are not the application.
var phpTests = []string{"tests", "test", "docs", "doc", "examples", "example", "demo"}

// plainPHP returns the component of a PHP project without composer.json: its pages, which the server gives as they are.
// Next to a frontend it is their folder; alone, the whole project, since the pages load files that are around them.
func (d *Detector) plainPHP(s *scan, found map[string]analysis.Component) (analysis.Component, bool) {
	i := slices.IndexFunc(d.rules.components, func(r compiled) bool { return r.fromPHP() })
	if i < 0 {
		return analysis.Component{}, false
	}
	file := s.firstPage()
	if file == "" || hasOtherServer(found, folder(file)) {
		return analysis.Component{}, false
	}
	c, ok := d.match(s, d.rules.components[i], file)
	if !ok {
		return analysis.Component{}, false
	}
	if !slices.ContainsFunc(keys(found), func(dir string) bool { return dir != "." && !inside(c.Path, dir) }) {
		c.Path = "."
	}
	return c, true
}

func keys(m map[string]analysis.Component) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

// hasOtherServer reports whether a component is a server that is not part of the pages at dir. A package.json without a
// known framework only builds their styles, and a composer.json in a folder of theirs is of a library, as PHPMailer.
func hasOtherServer(found map[string]analysis.Component, dir string) bool {
	for _, c := range found {
		unknown := c.Framework == analysis.FrameworkUnknown
		tools := unknown && path.Base(c.Evidence) == "package.json"
		library := unknown && c.Language == "php" && c.Path != dir && inside(dir, c.Path)
		if c.Kind != analysis.KindFrontend && !tools && !library {
			return true
		}
	}
	return false
}

// PHPPages is what the code of a PHP project says about the server that it needs.
type PHPPages struct {
	// First is the page that opens the project, relative to it, or "" when there is none.
	First string
	// Dumped is the version of PHP that phpMyAdmin wrote in an SQL file of the project, or "".
	Dumped string
	// Several is set when another folder has its own first page, as admin/ and user/: only the folder that has them all
	// serves the whole project, as XAMPP does.
	Several bool
	s       *scan
}

// dumpedPHP matches the version of PHP in the header of a dump of phpMyAdmin.
var dumpedPHP = regexp.MustCompile(`(?m)^-- PHP Version: (\d+\.\d+)`)

// ReadPHPPages reads the PHP project at dir.
func ReadPHPPages(ctx context.Context, dir string) (*PHPPages, error) {
	s := &scan{root: dir, cache: map[string][]byte{}}
	if err := s.walk(ctx); err != nil {
		return nil, err
	}
	p := &PHPPages{First: s.firstPage(), s: s}
	p.Several = p.First != "" && s.severalSites(folder(p.First))
	for _, rel := range s.files {
		if path.Ext(rel) != ".sql" {
			continue
		}
		if m := dumpedPHP.FindSubmatch(s.read(rel)); m != nil {
			p.Dumped = string(m[1])
			break
		}
	}
	return p, nil
}

// Shows reports whether the PHP code, without its comments, matches re.
func (p *PHPPages) Shows(re *regexp.Regexp) bool {
	return slices.ContainsFunc(p.s.files, func(rel string) bool {
		return path.Ext(rel) == ".php" && re.MatchString(p.s.code(rel))
	})
}

// ShowsNear is Shows only for the code in the folder of the first page.
func (p *PHPPages) ShowsNear(re *regexp.Regexp) bool {
	return slices.ContainsFunc(p.s.files, func(rel string) bool {
		return path.Ext(rel) == ".php" && inside(folder(p.First), rel) && re.MatchString(p.s.code(rel))
	})
}

// severalSites reports whether a folder outside dir has pages of its own. The usual folders for the pages have the
// whole site, and what is around them is not for the browser.
func (s *scan) severalSites(dir string) bool {
	if dir == "." || slices.Contains(webRoots, strings.ToLower(path.Base(dir))) {
		return false
	}
	files := slices.DeleteFunc(s.phpFiles(), func(rel string) bool { return inside(dir, rel) })
	return firstPage(files, func(rel string) string { return string(s.read(rel)) }) != ""
}

func (s *scan) firstPage() string {
	return firstPage(s.phpFiles(), func(rel string) string { return string(s.read(rel)) })
}

// phpFiles returns the pages of the project: its PHP files and its index.html.
func (s *scan) phpFiles() []string {
	return slices.DeleteFunc(slices.Clone(s.files), func(rel string) bool {
		page := strings.HasSuffix(rel, ".php") || path.Base(rel) == "index.html"
		return !page || slices.ContainsFunc(strings.Split(folder(rel), "/"), func(dir string) bool {
			return slices.Contains(phpTests, strings.ToLower(dir)) || strings.HasPrefix(dir, ".") && dir != "."
		})
	})
}

// FirstPages are the pages that open a PHP project, the best first. The ones after the index are for a project without
// any, whose author opens them by their name.
var FirstPages = []string{"index.php", "index.html", "home.php", "main.php", "login.php"}

// firstPage returns the first page of a PHP project among files, whose paths are relative to it, or "". It is the index
// that is nearest to the root; among several, the one of a usual folder for the pages. An index.html counts when it is
// next to PHP pages, and an index.php without code, which only hides its folder, does not. Without an index it is
// another of FirstPages.
func firstPage(files []string, read func(rel string) string) string {
	best := ""
	for _, rel := range files {
		if best != "" && !betterPage(rel, best) {
			continue
		}
		if isFirstPage(files, rel, read) {
			best = rel
		}
	}
	return best
}

// htmlPage matches a file that shows something by itself.
var htmlPage = regexp.MustCompile(`(?i)<(?:html|body|form)\b`)

func isFirstPage(files []string, rel string, read func(rel string) string) bool {
	switch rank := slices.Index(FirstPages, path.Base(rel)); {
	case rank < 0:
		return false
	case FirstPages[rank] == "index.html":
		return slices.ContainsFunc(files, func(other string) bool {
			return path.Ext(other) == ".php" && folder(other) == folder(rel)
		})
	}
	if path.Base(rel) != "index.php" && htmlPage.MatchString(read(rel)) {
		return true // a page may only send its form to another file, without any code
	}
	text := withoutSlashComments(read(rel), true)
	text = strings.NewReplacer("<?php", "", "<?", "", "?>", "").Replace(text)
	return strings.Contains(read(rel), "<?") && strings.TrimSpace(text) != ""
}

// betterPage reports whether a, one more file, is a better first page than b.
func betterPage(a, b string) bool {
	pa, pb := pageRank(a), pageRank(b)
	if ia, ib := pa < 2, pb < 2; ia != ib {
		return ia
	}
	return cmp.Or(depth(a)-depth(b), webRootRank(a)-webRootRank(b), strings.Compare(folder(a), folder(b)), pa-pb) < 0
}

// pageRank is the place of a file in FirstPages. Apache prefers index.html, but next to an index.php it is often the
// one that the server itself left.
func pageRank(rel string) int {
	if i := slices.Index(FirstPages, path.Base(rel)); i >= 0 {
		return i
	}
	return len(FirstPages)
}

func webRootRank(rel string) int {
	if i := slices.Index(webRoots, strings.ToLower(path.Base(folder(rel)))); i >= 0 {
		return i
	}
	return len(webRoots)
}

func isPlainPHP(c analysis.Component) bool {
	return c.Language == "php" && c.Framework == analysis.FrameworkUnknown
}

// phpDatabases returns the engines whose connections the PHP code opens, with the first file that does it. PHP has its
// drivers in its image, so no manifest names them.
func (d *Detector) phpDatabases(s *scan) []analysis.Database {
	var out []analysis.Database
	for _, engine := range d.rules.databases {
		for _, sig := range engine.signals {
			if !sig.PHP {
				continue
			}
			i := slices.IndexFunc(s.files, func(rel string) bool {
				return path.Ext(rel) == ".php" && sig.shows(s.code(rel))
			})
			if i >= 0 {
				out = append(out, analysis.Database{Engine: engine.engine, Evidence: s.files[i]})
				break
			}
		}
	}
	return out
}
