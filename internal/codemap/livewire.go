package codemap

import (
	"regexp"
	"strings"
)

var (
	livewireTag  = regexp.MustCompile(`<livewire:([\w.\-:]+)|@livewire\(\s*['"]([\w.\-:]+)['"]`)
	livewireRule = regexp.MustCompile(`(?s)#\[(?:Validate|Rule)\((.*?)\)\]\s*public\s+[\w?|\\ ]*\$(\w+)`)
	dash         = regexp.MustCompile(`(?:^|-)([a-z])`)
)

// livewire reads the components of Livewire that a Blade template shows: their view, and the rules of their class.
func (t *tree) livewire(f *file, depth int, seen map[string]bool) []Form {
	if !strings.HasSuffix(f.path, ".blade.php") {
		return nil
	}
	var out []Form
	for _, m := range livewireTag.FindAllStringSubmatch(f.text, -1) {
		name := strings.ReplaceAll(m[1]+m[2], ".", "/")
		g := t.find(f.path, "views/livewire/"+name+".blade.php", "views/components/"+name+".blade.php")
		if g == nil {
			continue
		}
		in := t.forms(g, depth+1, seen)
		if rules := t.livewireRules(f, name); len(rules) > 0 {
			for i := range in {
				in[i].Fields = enrich(in[i].Fields, rules)
			}
		}
		out = append(out, in...)
	}
	return out
}

func (t *tree) livewireRules(near *file, name string) []Field {
	var parts []string
	for _, p := range strings.Split(name, "/") {
		parts = append(parts, dash.ReplaceAllStringFunc(p,
			func(s string) string { return strings.ToUpper(strings.TrimPrefix(s, "-")) }))
	}
	g := t.find(near.path, "Livewire/"+strings.Join(parts, "/")+".php")
	if g == nil {
		return nil
	}
	out := formRequest(g)
	for _, m := range livewireRule.FindAllStringSubmatchIndex(g.text, -1) {
		args := split(g.text[m[2]:m[3]])
		if len(args) == 0 {
			continue
		}
		fd := Field{Name: g.text[m[4]:m[5]], Ref: g.ref(m[0])}
		fd.Rules, fd.Type = laravelRules(args[0], fd.Name, nil, fd.Ref)
		out = mergeFields(out, []Field{fd})
	}
	return out
}
