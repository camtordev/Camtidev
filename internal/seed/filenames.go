package seed

import (
	"io/fs"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/camtordev/bunji/internal/seed/synth"
)

// assetName matches a name of a file that a template builds with a column of a record and an extension of a picture:
// ERB and JSX ("#{bill.icon}.png", `${bill.icon}.png`), Blade ($bill->icon . '.png', {$bill->icon}.png) and the
// templates of Django ({{ bill.icon }}.png). The folder before it, when it says one, is kept (E-119).
var assetName = regexp.MustCompile(`(?:\{%\s*static\s+['"]([\w./-]*)['"]\s*%\}|([\w./-]*?))` +
	`(?:#\{|\$\{|\{\{\s*|\{?\$)(\w+)(?:\.|->)(\w+)\s*(?:\}\}|\})?` +
	`(?:\s*\.\s*['"])?\.(png|jpe?g|gif|svg|webp|ico)\b`)

// templateSources are the files where a template builds the name of a file.
var templateSources = []string{".erb", ".php", ".html", ".jinja", ".j2", ".jsx", ".tsx", ".js", ".vue", ".svelte"}

// assetRoots are where the frameworks keep the pictures that a name without a folder points to.
var assetRoots = []string{"app/assets/images", "public", "public/images", "public/img", "static", "assets",
	"src/assets"}

// fileNames returns, for each column with which a template builds the name of a picture, the names of the files that
// are there, without their extension: any other value breaks the page that shows it (E-119).
func fileNames(dir string) []synth.State {
	var out []synth.State
	eachSource(dir, func(ext string, read func() []byte) {
		if !slices.Contains(templateSources, ext) {
			return
		}
		for _, m := range assetName.FindAllStringSubmatch(string(read()), -1) {
			for _, name := range picturesIn(dir, m[1]+m[2], "."+m[5]) {
				out = append(out, synth.State{Of: m[3], Column: m[4], Value: name, Declared: true})
			}
		}
	})
	return out
}

// picturesIn returns the names, without extension, of the files with ext in the folder that a template names before
// the name; with no folder, the ones at the roots of the pictures.
func picturesIn(dir, folder, ext string) []string {
	folder = strings.Trim(path.Clean("/"+strings.TrimPrefix(folder, "static/")), "/")
	folder = strings.TrimPrefix(folder, "static/")
	if strings.Contains(folder, "..") {
		return nil
	}
	var out []string
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() && (d.Name() == "node_modules" || d.Name() == ".git" || d.Name() == "vendor") {
			return filepath.SkipDir
		}
		rel, rerr := filepath.Rel(dir, filepath.Dir(p))
		if d.IsDir() || rerr != nil || !strings.EqualFold(filepath.Ext(p), ext) {
			return nil
		}
		rel = filepath.ToSlash(rel)
		inside := folder != "" && (rel == folder || strings.HasSuffix(rel, "/"+folder))
		if inside || folder == "" && slices.Contains(assetRoots, rel) {
			out = append(out, strings.TrimSuffix(d.Name(), filepath.Ext(p)))
		}
		return nil
	})
	slices.Sort(out)
	return slices.Compact(out)
}
