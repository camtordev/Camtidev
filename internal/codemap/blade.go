package codemap

import (
	"regexp"
	"slices"
	"strings"
)

var (
	bladeProp    = regexp.MustCompile(`['"](\w+)['"]\s*=>\s*(['"][^'"]*['"])`)
	bladeFrame   = regexp.MustCompile(`(?i)layout|slot|header|footer|nav`)
	doubleUnders = regexp.MustCompile(`__(\w+)__`)
)

// component reads the fields of <x-inputs.text name="title">: the file of the component with the values of the tag in
// the place of its variables. A component can also be a whole form, such as a search box.
func (t *tree) bladeComponent(f *file, x tag, depth int) []Form {
	if !strings.HasPrefix(x.name, "x-") || !strings.HasSuffix(f.path, ".blade.php") || depth > 2 ||
		bladeFrame.MatchString(x.name) {
		return nil
	}
	g := t.find(f.path, "views/components/"+strings.ReplaceAll(x.name[2:], ".", "/")+".blade.php")
	if g == nil || g == f {
		return nil
	}
	body, given := filledComponent(g.text, x)
	out := t.ownFormsAt(&file{path: g.path, ext: g.ext, text: body}, depth+1)
	for i := range out {
		for j := range out[i].Fields {
			placeField(&out[i], j, f, x, given)
		}
	}
	return slices.DeleteFunc(out, func(x Form) bool { return len(x.Fields) == 0 })
}

// filledComponent writes in the body of a component the values that it declares and the ones that the tag gives.
func filledComponent(body string, x tag) (string, map[string]string) {
	given := map[string]string{}
	for _, m := range bladeProp.FindAllStringSubmatch(body[:min(len(body), 1500)], -1) {
		given[m[1]], _ = str(m[2])
	}
	for k, v := range x.attrs {
		if !strings.HasPrefix(k, ":") && !varying.MatchString(v) {
			given[k] = v
		}
	}
	for k, v := range given {
		body = regexp.MustCompile(`\{\{\s*\$`+k+`\s*\}\}`).ReplaceAllLiteralString(body, v)
	}
	return body, given
}

// placeField gives to a field of a component what the tag that uses it says.
func placeField(form *Form, j int, f *file, x tag, given map[string]string) {
	fd := &form.Fields[j]
	fd.Label = cmpOr(given["label"], fd.Label)
	if v := x.attrs["required"]; (v == "true" || v == "required") && len(form.Fields) == 1 {
		fd.Rules = mergeRules(fd.Rules, []Rule{{Type: "required", Ref: f.ref(x.off)}})
	}
	if o := x.attrs[":options"]; o != "" && fd.Type == "select" {
		fd.Options = arrayLabels(o)
	}
	if form.Action == "" {
		fd.Ref = f.ref(x.off)
	}
}

// arrayLabels reads ['a' => 'Label A'].
func arrayLabels(s string) []string {
	var out []string
	for _, e := range split(inside(s, strings.IndexByte(s, '['))) {
		if v := strs(e); len(v) > 0 {
			out = append(out, v[len(v)-1])
		}
	}
	return out
}

// fillFragment writes the values of a call inside a fragment of Thymeleaf, by name or by position.
func fillFragment(body, declared string, args []string) (filled string, given map[string]string) {
	given = map[string]string{}
	kw, rest := named(args)
	for k, v := range kw {
		if s, ok := str(v); ok {
			given[k] = s
		}
	}
	if i := strings.IndexByte(declared, '('); i >= 0 {
		for j, p := range split(inside(declared, i)) {
			if j < len(rest) {
				if s, ok := str(rest[j]); ok {
					given[p] = s
				}
			}
		}
	}
	for k, v := range given {
		body = strings.ReplaceAll(body, "${"+k+"}", v)
	}
	return doubleUnders.ReplaceAllString(body, "$1"), given
}
