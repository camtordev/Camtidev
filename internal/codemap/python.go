package codemap

import (
	"path"
	"regexp"
	"slices"
	"strings"
)

// pyDef is a function or a class of Python.
type pyDef struct {
	kind, name string
	args       []string // args are the parameters of a function or the bases of a class.
	decorators []string
	body       string
	start      int // start is the offset of the body.
	off        int
	file       *file
	parent     *pyDef
}

var pyHead = regexp.MustCompile(`(?m)^([ \t]*)(?:async[ \t]+)?(def|class)[ \t]+(\w+)[ \t]*`)

func (t *tree) pyIndex() {
	t.py = map[string][]*pyDef{}
	for _, f := range t.with(".py") {
		for _, d := range pyDefs(f) {
			t.py[d.name] = append(t.py[d.name], d)
		}
	}
}

// pyDefs returns the functions and classes of a file, with the methods of each class.
func pyDefs(f *file) []*pyDef {
	var out, open []*pyDef
	var indents []int
	for _, m := range pyHead.FindAllStringSubmatchIndex(f.text, -1) {
		d := pyRead(f, m)
		indent := m[3] - m[2]
		for len(indents) > 0 && indents[len(indents)-1] >= indent {
			indents, open = indents[:len(indents)-1], open[:len(open)-1]
		}
		if len(open) > 0 {
			d.parent = open[len(open)-1]
		}
		indents, open = append(indents, indent), append(open, d)
		out = append(out, d)
	}
	return out
}

func pyRead(f *file, m []int) *pyDef {
	s := f.text
	d := &pyDef{kind: s[m[4]:m[5]], name: s[m[6]:m[7]], file: f, off: m[6]}
	at := m[1]
	if at < len(s) && s[at] == '(' {
		d.args = split(inside(s, at))
		if e := closing(s, at); e > 0 {
			at = e
		}
	}
	if c := strings.IndexByte(s[at:], ':'); c >= 0 {
		at += c + 1
	}
	d.start = at
	d.body = pyBlock(s, at, m[3]-m[2])
	d.decorators = pyDecorators(s[:m[0]], m[3]-m[2])
	return d
}

// pyBlock is the text after at that has more indentation than indent.
func pyBlock(s string, at, indent int) string {
	i := at
	for i < len(s) {
		n := strings.IndexByte(s[i:], '\n')
		if n < 0 {
			return s[at:]
		}
		i += n + 1
		line := s[i:]
		w := len(line) - len(strings.TrimLeft(line, " \t"))
		if w < len(line) && line[w] != '\n' && line[w] != '\r' && w <= indent && !strings.ContainsRune(")]}",
			rune(line[w])) {
			return s[at:i]
		}
	}
	return s[at:]
}

var decoratorStart = regexp.MustCompile(`(?m)^([ \t]*)@`)

// pyDecorators reads the decorators that end right before a definition.
func pyDecorators(before string, indent int) []string {
	from := max(0, len(before)-4000)
	at := decoratorStart.FindAllStringSubmatchIndex(before[from:], -1)
	end := len(before)
	var out []string
	for _, m := range slices.Backward(at) {
		s := from + m[1]
		text := strings.TrimSpace(before[s:end])
		if m[3]-m[2] != indent || !oneCall(text) {
			break
		}
		out = append(out, text)
		end = from + m[0]
	}
	slices.Reverse(out)
	return out
}

// oneCall tells whether the text is a name with at most one call and nothing after it.
func oneCall(s string) bool {
	i := strings.IndexByte(s, '(')
	if i < 0 {
		return !strings.ContainsAny(s, "\n =")
	}
	return closing(s, i) == len(s)-1
}

// call returns the name and the arguments of a text such as "app.route('/x')".
func call(s string) (name string, args []string) {
	i := strings.IndexByte(s, '(')
	if i < 0 {
		return strings.TrimSpace(s), nil
	}
	return strings.TrimSpace(s[:i]), split(inside(s, i))
}

// def returns the definition with a name, the one closest to near first.
func (t *tree) def(near *file, kind, name string) *pyDef {
	name = name[strings.LastIndexByte(name, '.')+1:]
	var best *pyDef
	score := -1
	for _, d := range t.py[name] {
		s := common(d.file.path, near.path)
		if d.file == near {
			s += 100
		}
		if d.kind == kind && s > score {
			best, score = d, s
		}
	}
	return best
}

// methods returns the methods of a class, the ones of its bases too.
func (t *tree) methods(c *pyDef) map[string]*pyDef {
	out := map[string]*pyDef{}
	for _, b := range slices.Backward(t.lineage(c)) {
		for _, list := range t.py {
			for _, d := range list {
				if d.parent == b && d.kind == "def" {
					out[d.name] = d
				}
			}
		}
	}
	return out
}

// lineage returns the class and its bases that are in the project, in order of resolution.
func (t *tree) lineage(c *pyDef) []*pyDef {
	out := []*pyDef{c}
	for i := 0; i < len(out) && i < 20; i++ {
		for _, a := range out[i].args {
			if b := t.def(out[i].file, "class", a); b != nil && !slices.Contains(out, b) {
				out = append(out, b)
			}
		}
	}
	return out
}

// attr returns the value of an attribute of a class, looking in its bases.
func (t *tree) attr(c *pyDef, name string) (string, *pyDef) {
	re := regexp.MustCompile(`(?m)^[ \t]+` + name + `[ \t]*(?::[^=\n]+)?=[ \t]*`)
	for _, b := range t.lineage(c) {
		if m := re.FindStringIndex(b.body); m != nil {
			return pyValue(b.body, m[1]), b
		}
	}
	return "", nil
}

// pyValue reads an expression until the end of its line, or of its brackets.
func pyValue(s string, at int) string {
	for i := at; i < len(s); i++ {
		switch {
		case strings.IndexByte("([{", s[i]) >= 0:
			if j := closing(s, i); j > 0 {
				i = j
			}
		case quoteAt(s, i):
			i += stringLen(s, i) - 1
		case s[i] == '\n' && (i == 0 || s[i-1] != '\\'):
			return strings.TrimSpace(s[at:i])
		}
	}
	return strings.TrimSpace(s[at:])
}

var pyFrom = regexp.MustCompile(`(?m)^[ \t]*from[ \t]+([\w.]+)[ \t]+import[ \t]+(\([^)]*\)|[^\n]*(?:\\\n[^\n]*)*)`)

// pyImport finds where a name of a file comes from: the file and the name there.
func (t *tree) pyImport(f *file, name string) (*file, string) {
	for _, m := range pyFrom.FindAllStringSubmatch(f.text, -1) {
		for _, x := range strings.Split(strings.Trim(m[2], "()"), ",") {
			w := strings.Fields(strings.ReplaceAll(x, "\\", " "))
			if len(w) == 0 || w[len(w)-1] != name {
				continue
			}
			mod := t.pyModule(f, m[1])
			if sub := t.pyFile(path.Join(mod, w[0])); sub != nil {
				return sub, ""
			}
			if g := t.pyFile(mod); g != nil {
				return g, w[0]
			}
		}
	}
	return nil, ""
}

// pyModule turns "..auth.views" into a path without extension.
func (t *tree) pyModule(f *file, mod string) string {
	rest := strings.TrimLeft(mod, ".")
	dots := len(mod) - len(rest)
	p := strings.ReplaceAll(rest, ".", "/")
	if dots == 0 {
		return p
	}
	dir := path.Dir(f.path)
	for range dots - 1 {
		dir = path.Dir(dir)
	}
	return path.Join(dir, p)
}

// pyFile finds a module; the root of the project can be a folder above it.
func (t *tree) pyFile(mod string) *file {
	if mod == "" || mod == "." {
		return t.files["__init__.py"]
	}
	return t.find("", mod+".py", mod+"/__init__.py")
}

// original is the short name of a class before "import X as Y".
func (t *tree) original(f *file, name string) string {
	name = name[strings.LastIndexByte(name, '.')+1:]
	for _, m := range pyFrom.FindAllStringSubmatch(f.text, -1) {
		for _, x := range strings.Split(strings.Trim(m[2], "()"), ",") {
			if w := strings.Fields(x); len(w) == 3 && w[1] == "as" && w[2] == name {
				return w[0]
			}
		}
	}
	return name
}

var pyConst = regexp.MustCompile(`(?m)^[ \t]*([A-Z][A-Z0-9_]+)[ \t]*=[ \t]*`)

// settings reads the constants of the files of settings.
func (t *tree) settings() map[string]string {
	if t.conf == nil {
		t.conf = map[string]string{}
		for _, f := range t.with(".py") {
			if !strings.Contains(f.path, "settings") && !strings.Contains(f.path, "/conf") {
				continue
			}
			for _, m := range pyConst.FindAllStringSubmatchIndex(f.text, -1) {
				if name := f.text[m[2]:m[3]]; t.conf[name] == "" {
					t.conf[name] = pyValue(f.text, m[1])
				}
			}
		}
	}
	return t.conf
}

// setting replaces settings.NAME with its value.
func (t *tree) setting(s string) string {
	if name, ok := strings.CutPrefix(strings.TrimSpace(s), "settings."); ok {
		return t.settings()[name]
	}
	return s
}

var pyChoice = regexp.MustCompile(`(?m)^[ \t]*(?:if[ \t]+([^\n]+):[ \t]*\n[ \t]*)?return[ \t]+(\w+)[ \t]*$`)

// chosen reads a function that returns one class or another by the settings; empty when it depends on something else.
func (t *tree) chosen(body string) string {
	for _, m := range pyChoice.FindAllStringSubmatch(body, -1) {
		if m[1] == "" {
			return m[2]
		}
		any := false
		for _, x := range strings.Split(m[1], " or ") {
			v := t.setting(x)
			if v != "True" && v != "False" {
				return ""
			}
			any = any || v == "True"
		}
		if any {
			return m[2]
		}
	}
	return ""
}
