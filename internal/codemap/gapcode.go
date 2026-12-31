package codemap

import (
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// seed is a place where the code of a gap begins: a definition, or a file whole.
type seed struct {
	place
	whole bool
}

// maxWhole is how much of a file goes when it goes whole.
const maxWhole = maxGap / 2

var modelOfField = regexp.MustCompile(`^(\w+)\[`)

// at is the place of a reference such as app/views.py:12.
func (t *tree) at(ref string) (place, bool) {
	name, line, _ := strings.Cut(ref, ":")
	f := t.files[name]
	n, _ := strconv.Atoi(line)
	if f == nil || n == 0 {
		return place{}, false
	}
	off := 0
	for range n - 1 {
		off += strings.IndexByte(f.text[off:], '\n') + 1
	}
	return place{f, off}, true
}

// seedsOf are the places that say how the fields of a screen are checked: the function that receives them, the class
// of the model that their names carry, as in category[name], and the component or the file that draws them.
func (t *tree) seedsOf(screen, to Route, index map[string][]place) []seed {
	var out []seed
	add := func(p place, whole bool) {
		if !slices.ContainsFunc(out, func(s seed) bool { return s.f == p.f && (s.whole || s.off == p.off) }) {
			out = append(out, seed{p, whole})
		}
	}
	if p, ok := t.at(to.Ref); ok {
		add(p, p.f.ext == ".php" && p.off == 0)
	}
	for _, f := range screen.Fields {
		if m := modelOfField.FindStringSubmatch(f.Name); m != nil {
			for _, d := range index[classNamed(m[1])] {
				add(d, false)
			}
		}
	}
	for _, f := range screen.Fields {
		p, ok := t.at(f.Ref)
		if !ok {
			continue
		}
		switch p.f.ext {
		case ".tsx", ".jsx", ".vue", ".svelte", ".ts", ".js":
			add(place{p.f, 0}, true)
		default:
			if !styleOf(p.f.ext).markup {
				add(p, false)
			}
		}
	}
	return out
}

// classNamed is the name of a class from the name of a thing: order_item gives OrderItem.
func classNamed(s string) string {
	var out strings.Builder
	for _, w := range strings.Split(s, "_") {
		if w != "" {
			out.WriteString(strings.ToUpper(w[:1]) + w[1:])
		}
	}
	return out.String()
}

// around returns the code of the seeds and the definitions of the project that they name, up to maxGap.
func (t *tree) around(seeds []seed, index map[string][]place) string {
	var out strings.Builder
	seen := map[place]bool{}
	for todo := seeds; len(todo) > 0 && out.Len() < maxGap; todo = todo[1:] {
		p := todo[0]
		p.off = strings.LastIndexByte(p.f.text[:p.off], '\n') + 1
		if seen[p.place] {
			continue
		}
		seen[p.place] = true
		body, room := p.f.text, min(maxWhole, maxGap-out.Len())
		if !p.whole {
			body, room = p.f.block(p.off), maxGap-out.Len()
		}
		if line, _, _ := strings.Cut(body, "\n"); p.whole || !imported.MatchString(line) {
			numbered(&out, p.place, body, room)
		}
		for _, w := range identity.FindAllString(body, -1) {
			if ds := index[w]; len(ds) > 0 && len(ds) < 8 {
				todo = append(todo, seed{place: slices.MaxFunc(ds, func(a, b place) int {
					return common(path.Dir(a.f.path), p.f.path) - common(path.Dir(b.f.path), p.f.path)
				})})
			}
		}
	}
	return out.String()
}
