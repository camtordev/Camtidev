package mount

import (
	"regexp"
	"strings"
)

// maxHops bounds how many imports are followed to find where a blueprint is defined.
const maxHops = 4

var (
	flaskBlueprint = regexp.MustCompile(`(?m)^[ \t]*(\w+)[ \t]*=[ \t]*(?:\w+\.)?Blueprint\(`)
	flaskRegister  = regexp.MustCompile(`([\w.]+)\.register_blueprint\(`)
	flaskRoute     = regexp.MustCompile(`(?m)^[ \t]*(?:@([\w.]+)\.(?:route|get|post|put|patch|delete)\(|` +
		`([\w.]+)\.add_url_rule\()`)
)

// flask finds the blueprints of a Flask project, where they are registered and which routes they hold.
type flask struct {
	src     *source
	imports map[string]map[string]pyImportRef
	// own is the url_prefix of each blueprint given to Blueprint(...), "" when it has none.
	own map[node]string
}

// scanFlask mounts every blueprint under the url_prefix of its register_blueprint, which overrides the one of
// Blueprint(...), or else under its own; a blueprint registered on another blueprint is nested under it. Each
// route decorator of a file is a line of the blueprint it decorates.
func scanFlask(src *source, t *Table) {
	fl := &flask{src: src, imports: map[string]map[string]pyImportRef{}, own: map[node]string{}}
	files := src.byLang(langPython)
	for _, f := range files {
		fl.imports[f.rel] = pyImports(f.text)
		for _, m := range flaskBlueprint.FindAllStringSubmatchIndex(f.text, -1) {
			args, _, _ := callArgs(f.text, m[1]-1)
			prefix, _ := keyword(splitArgs(args), "url_prefix")
			fl.own[varNode(f.rel, f.text[m[2]:m[3]])] = prefix
		}
	}
	if len(fl.own) == 0 {
		return
	}
	for _, f := range files {
		fl.registrations(f, t.g)
	}
	for bp, prefix := range fl.own {
		if !t.g.mounted(bp) && prefix != "" {
			t.g.mount(bp, "", prefix)
		}
	}
	for _, f := range files {
		fl.routes(f, t)
	}
}

func (fl *flask) registrations(f *srcFile, g *graph) {
	for _, m := range flaskRegister.FindAllStringSubmatchIndex(f.text, -1) {
		args, _, ok := callArgs(f.text, m[1]-1)
		parts := splitArgs(args)
		if !ok || len(parts) == 0 {
			continue
		}
		child, found := fl.blueprint(f.rel, parts[0], 0)
		if !found {
			continue
		}
		prefix, set := keyword(parts[1:], "url_prefix")
		if !set {
			prefix = fl.own[child]
		}
		parent, _ := fl.blueprint(f.rel, f.text[m[2]:m[3]], 0)
		g.mount(child, parent, prefix)
	}
}

func (fl *flask) routes(f *srcFile, t *Table) {
	first := true
	for _, m := range flaskRoute.FindAllStringSubmatchIndex(f.text, -1) {
		recv := ""
		if m[2] >= 0 {
			recv = f.text[m[2]:m[3]]
		} else {
			recv = f.text[m[4]:m[5]]
		}
		n, _ := fl.blueprint(f.rel, recv, 0)
		t.addLine(f.rel, f.line(m[0]), n)
		if first {
			t.file(f.rel).def = n
			first = false
		}
	}
}

// blueprint returns the blueprint that the expression name means in the file rel: a Blueprint of the file, an
// imported one, or an attribute of an imported module (auth.bp). It returns "" when name is not a blueprint.
func (fl *flask) blueprint(rel, name string, hops int) (node, bool) {
	if hops > maxHops {
		return "", false
	}
	if head, attr, ok := strings.Cut(name, "."); ok {
		mod := fl.moduleOf(rel, head)
		if mod == "" {
			return "", false
		}
		return fl.blueprint(mod, attr, hops+1)
	}
	if n := varNode(rel, name); fl.defined(n) {
		return n, true
	}
	imp, ok := fl.imports[rel][name]
	if !ok || imp.name == "" {
		return "", false
	}
	mod := fl.src.pyModule(rel, imp.module)
	if mod == "" {
		return "", false
	}
	return fl.blueprint(mod, imp.name, hops+1)
}

func (fl *flask) defined(n node) bool {
	_, ok := fl.own[n]
	return ok
}

// moduleOf returns the file of the module that the local name means in rel ("import app.auth as auth",
// "from app import auth"), or "".
func (fl *flask) moduleOf(rel, name string) string {
	imp, ok := fl.imports[rel][name]
	if !ok {
		return ""
	}
	if imp.name == "" {
		return fl.src.pyModule(rel, imp.module)
	}
	return fl.src.pyModule(rel, subModule(imp.module, imp.name))
}
