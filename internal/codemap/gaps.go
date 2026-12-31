package codemap

import (
	"encoding/json"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// maxGap is how much code goes with one gap, in bytes.
const maxGap = 2600

// Gap is something that the readers saw and could not explain, with the few lines of code where the answer can be.
type Gap struct {
	ID     string   `json:"id"`
	Kind   string   `json:"kind"` // Kind is rules or access.
	Fields []string `json:"fields,omitempty"`
	Known  []string `json:"known,omitempty"`
	Files  []string `json:"files,omitempty"` // Files are the files of the screens whose access is not known.
	Code   string   `json:"code"`            // Code has "@path" and then "line|text".
	screen []int
}

var (
	defined = regexp.MustCompile(`(?m)^[ \t]*(?:(?:export|default|async|public|private|protected|static|final|` +
		`abstract)\s+)*(?:def|class|function|func(?:\s+\([^)]*\))?)\s+(\w+)|^[ \t]*(?:exports\.|(?:const|` +
		`let|var)\s+)(\w+)\s*=|^[ \t]+(?:(?:public|private|protected|static|` +
		`async)\s+)+[\w<>\[\], ]*?(\w+)\s*\([^;{]*\)[^;{]*\{`)
	identity  = regexp.MustCompile(`\b[A-Za-z_]\w{2,}\b`)
	complains = regexp.MustCompile("(?i)(?:flash|errors?|message|msg|raise|throw|add_error|abort|fail|" +
		"warning)\\b[^\\n]{0,60}?['\"`]([^'\"`\\n]{6,})['\"`]")
	praise   = regexp.MustCompile(`(?i)success|added|updated|deleted|created|saved|sent|welcome|thank|published`)
	imported = regexp.MustCompile(`^\s*(?:import|from|use|require|(?:const|let|var)\s+\S+\s*=\s*require)\b`)
	noAsk    = []string{"checkbox", "radio", "file", "hidden", "search"}
)

type place struct {
	f   *file
	off int
}

// Gaps returns what is worth asking: the requests with a complaint that no rule explains or with fields without any
// rule, and the middlewares that decide the access of screens without a guard.
func (m *Map) Gaps() []Gap {
	index := m.tree.definitions()
	var out []Gap
	for i, r := range m.Routes {
		if !r.Page {
			continue
		}
		if g, ok := m.rulesGap(i, index); ok {
			out = append(out, g)
		}
	}
	return append(out, m.accessGap()...)
}

func (t *tree) definitions() map[string][]place {
	out := map[string][]place{}
	for _, p := range t.paths {
		f := t.files[p]
		if styleOf(f.ext).markup || f.ext == ".sql" {
			continue
		}
		for _, x := range defined.FindAllStringSubmatchIndex(f.text, -1) {
			for g := 2; g < len(x); g += 2 {
				if x[g] >= 0 {
					n := f.text[x[g]:x[g+1]]
					out[n] = append(out[n], place{f, x[g]})
				}
			}
		}
	}
	return out
}

// sender is the route that receives what a screen sends.
func (m *Map) sender(r Route) *Route {
	for _, f := range r.Forms {
		for i := range m.Routes {
			x := &m.Routes[i]
			if f.Method != "" && f.Method != "GET" && x.Method == f.Method && shape(x.Path) == shape(f.Action) {
				return x
			}
		}
	}
	for i := range m.Routes {
		if x := &m.Routes[i]; x.Method == "POST" && shape(x.Path) == shape(r.Path) {
			return x
		}
	}
	return nil
}

func (m *Map) rulesGap(i int, index map[string][]place) (Gap, bool) {
	r := m.Routes[i]
	to := m.sender(r)
	if to == nil || len(r.Fields) == 0 {
		return Gap{}, false
	}
	g := Gap{ID: r.Path, Kind: "rules", screen: []int{i}}
	bare := true
	said := ""
	for _, f := range r.Fields {
		g.Fields = append(g.Fields, f.Name)
		bare = bare && (len(f.Rules) == 0 || slices.Contains(noAsk, f.Type))
		for _, q := range f.Rules {
			g.Known = append(g.Known, strings.TrimSpace(baseName(f.Name)+" "+q.Type+" "+q.Value))
			said += q.Message + "\n"
		}
	}
	code := m.tree.around(to.Ref, index)
	if code == "" {
		return g, false
	}
	open := false
	for _, x := range complains.FindAllStringSubmatch(code, -1) {
		open = open || (!strings.Contains(said, x[1]) && !praise.MatchString(x[0]))
	}
	g.Code = code
	return g, bare || open
}

// around returns the function of a reference and the definitions of the project that it names, up to maxGap.
func (t *tree) around(ref string, index map[string][]place) string {
	name, line, _ := strings.Cut(ref, ":")
	f := t.files[name]
	n, _ := strconv.Atoi(line)
	if f == nil || n == 0 {
		return ""
	}
	off := 0
	for range n - 1 {
		off += strings.IndexByte(f.text[off:], '\n') + 1
	}
	var out strings.Builder
	seen := map[place]bool{}
	for todo := []place{{f, off}}; len(todo) > 0 && out.Len() < maxGap; todo = todo[1:] {
		p := todo[0]
		p.off = strings.LastIndexByte(p.f.text[:p.off], '\n') + 1
		if seen[p] {
			continue
		}
		seen[p] = true
		body := p.f.block(p.off)
		if line, _, _ := strings.Cut(body, "\n"); !imported.MatchString(line) {
			numbered(&out, p, body, maxGap-out.Len())
		}
		for _, w := range identity.FindAllString(body, -1) {
			if ds := index[w]; len(ds) > 0 && len(ds) < 8 {
				todo = append(todo, slices.MaxFunc(ds, func(a, b place) int {
					return common(a.f.path, p.f.path) - common(b.f.path, p.f.path)
				}))
			}
		}
	}
	return out.String()
}

// block is the text of the definition or the statement that starts in a line.
func (f *file) block(off int) string {
	s := f.text
	switch f.ext {
	case ".py":
		return s[off:min(len(s), off+len(pyBlock(s, off, len(s[off:])-len(strings.TrimLeft(s[off:], " \t")))))]
	case ".rb":
		indent := s[off : off+len(s[off:])-len(strings.TrimLeft(s[off:], " \t"))]
		if e := strings.Index(s[off:], "\n"+indent+"end"); e > 0 {
			return s[off : off+e+4+len(indent)]
		}
		return ""
	}
	for i := off; i < len(s); i++ {
		switch {
		case s[i] == '{' || s[i] == '(' || s[i] == '[':
			e := closing(s, i)
			if e < 0 {
				return ""
			}
			i = e
			if s[e] == '}' {
				return s[off : e+1]
			}
		case quoteAt(s, i):
			i += stringLen(s, i) - 1
		case s[i] == ';', s[i] == '\n' && statementEnds(s, i):
			return s[off:i]
		}
	}
	return s[off:]
}

func numbered(out *strings.Builder, p place, body string, room int) {
	n := 1 + strings.Count(p.f.text[:p.off], "\n")
	out.WriteString("@" + p.f.path + "\n")
	for i, l := range strings.Split(body, "\n") {
		if strings.TrimSpace(l) == "" || imported.MatchString(l) {
			continue
		}
		x := fmt.Sprintf("%d|%s\n", n+i, strings.ReplaceAll(l, "    ", " "))
		if room -= len(x); room < 0 {
			return
		}
		out.WriteString(x)
	}
}

func (m *Map) accessGap() []Gap {
	var out []Gap
	for _, f := range m.tree.with(".py", ".js", ".ts", ".php", ".rb", ".java") {
		at := strings.Index(f.text, "def process_view")
		if at < 0 && !regexp.MustCompile(`^(?:src/)?middleware\.(?:js|ts)$`).MatchString(f.path) {
			continue
		}
		g := Gap{ID: f.path, Kind: "access"}
		for i, r := range m.Routes {
			if len(r.Guards) > 0 || !r.Page {
				continue
			}
			g.screen = append(g.screen, i)
			name, _, _ := strings.Cut(r.Ref, ":")
			g.Files = addAll(g.Files, []string{name})
		}
		if len(g.screen) == 0 {
			continue
		}
		var code strings.Builder
		numbered(&code, place{f, 0}, f.text, maxGap)
		g.Code = code.String()
		out = append(out, g)
	}
	return out
}

// Loose is a text that an LLM may write as a number, a list or nothing.
type Loose string

// UnmarshalJSON reads any value as its text.
func (l *Loose) UnmarshalJSON(data []byte) error {
	var v any
	if err := json.Unmarshal(data, &v); err != nil {
		return err
	}
	switch x := v.(type) {
	case nil:
		*l = ""
	case []any:
		var parts []string
		for _, p := range x {
			parts = append(parts, fmt.Sprint(p))
		}
		*l = Loose(strings.Join(parts, ","))
	case float64:
		*l = Loose(strconv.FormatFloat(x, 'f', -1, 64))
	default:
		*l = Loose(fmt.Sprint(x))
	}
	return nil
}

// Answer is what an LLM proposes for a gap. Line is the "path:line" that proves it.
type Answer struct {
	Field   string `json:"field,omitempty"`
	Type    string `json:"type,omitempty"`
	Value   Loose  `json:"value,omitempty"`
	Message string `json:"message,omitempty"`
	File    string `json:"file,omitempty"` // File is the file of the screens that a middleware protects.
	Guard   string `json:"guard,omitempty"`
	Line    string `json:"line"`
}

var ruleKinds = []string{"required", "minLength", "maxLength", "min", "max", "email", "url", "unique", "equalTo",
	"pattern",
	"in", "accept", "maxSize", "image", "exists", "custom"}

// Accept adds a proposal to the map when its proof holds, or says why not. The proof is mechanical: the line was sent,
// the field was asked, and the value, the message and the field are written next to that line.
func (m *Map) Accept(g Gap, a Answer) string {
	near := nearby(g.Code, a.Line, 6)
	if near == "" {
		return "the line was not sent"
	}
	if g.Kind == "access" {
		return m.acceptAccess(g, a)
	}
	r := &m.Routes[g.screen[0]]
	i := slices.IndexFunc(r.Fields, func(f Field) bool { return sameName(f.Name, a.Field) })
	switch {
	case i < 0:
		return "the screen does not have that field"
	case !slices.Contains(ruleKinds, a.Type):
		return "it is not a kind of rule"
	case !strings.Contains(strings.ToLower(near), strings.ToLower(baseName(a.Field))):
		return "the field is not next to that line"
	case a.Message != "" && !strings.Contains(near, a.Message):
		return "the message is not next to that line"
	case a.Value != "" && !hasAll(near, string(a.Value)):
		return "the value is not next to that line"
	case a.Type == "minLength" && a.Value == "0":
		return "it limits nothing"
	case a.Value == "" && slices.Contains([]string{"minLength", "maxLength", "min", "max", "equalTo", "in",
		"maxSize"}, a.Type):
		return "it has no value"
	case slices.ContainsFunc(r.Fields[i].Rules, func(x Rule) bool { return x.Type == a.Type }):
		return "it was already known"
	}
	r.Fields[i].Rules = append(slices.Clone(r.Fields[i].Rules),
		Rule{Type: a.Type, Value: string(a.Value), Message: a.Message, Ref: a.Line, AI: true})
	return ""
}

func hasAll(near, value string) bool {
	for _, v := range strings.Split(value, ",") {
		if !strings.Contains(near, strings.TrimSpace(v)) {
			return false
		}
	}
	return true
}

func (m *Map) acceptAccess(g Gap, a Answer) string {
	if a.Guard == "" || len(a.Guard) > 80 || !slices.Contains(g.Files, a.File) {
		return "it does not name one of the files"
	}
	stem := strings.TrimSuffix(path.Base(a.File), path.Ext(a.File))
	if !strings.Contains(g.Code, stem) {
		return "the middleware does not name that file"
	}
	for _, i := range g.screen {
		r := m.Routes[i]
		if name, _, _ := strings.Cut(r.Ref, ":"); name == a.File && !exempt(r, g.Code) {
			m.Routes[i].Guards = []string{a.Guard + " (AI, " + a.Line + ")"}
		}
	}
	return ""
}

// exempt tells whether a screen may be an exception of a middleware: the login, or a route that the middleware names.
func exempt(r Route, code string) bool {
	name := r.Name[strings.LastIndexAny(r.Name, ":.")+1:]
	return (name != "" && regexp.MustCompile(`['":]`+regexp.QuoteMeta(name)+`['"]`).MatchString(code)) ||
		slices.ContainsFunc(r.Fields, func(f Field) bool { return f.Name == "password" && len(r.Fields) < 4 })
}

// nearby returns the lines of the code sent that are close to a reference.
func nearby(code, ref string, n int) string {
	lines := strings.Split(code, "\n")
	name, line, _ := strings.Cut(ref, ":")
	here := ""
	at := slices.IndexFunc(lines, func(l string) bool {
		if p, ok := strings.CutPrefix(l, "@"); ok {
			here = p
		}
		return here == name && strings.HasPrefix(l, line+"|")
	})
	if at < 0 || ref == "" {
		return ""
	}
	return strings.Join(lines[max(0, at-n):min(len(lines), at+n+1)], "\n")
}
