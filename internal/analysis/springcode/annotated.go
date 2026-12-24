package springcode

import (
	"strconv"
	"strings"

	ts "github.com/tree-sitter/go-tree-sitter"

	"github.com/camtordev/bunji/internal/model"
)

// The annotations that protect a method, by the family that a configuration turns on.
var annotationFamily = map[string]string{"PreAuthorize": "prePost", "Secured": "secured", "RolesAllowed": "jsr250",
	"PermitAll": "jsr250", "DenyAll": "jsr250"}

// annotatedGuard is what one annotation asks for.
type annotatedGuard struct {
	who      access
	evidence model.Evidence
}

// byFamily are the annotations of a declaration; the ones of a method replace the ones of its class.
type byFamily map[string]annotatedGuard

// annotated are the guards of the methods, by "file:line" of the name of the method.
type annotated map[string]byFamily

// annotatedMethods reads the annotations of the project. Spring ignores them unless a class turns them on.
func (p *project) annotatedMethods() annotated {
	on := p.families()
	out := annotated{}
	if len(on) == 0 {
		return out
	}
	own := p.composed(on)
	for _, f := range p.files {
		each(f.tree.RootNode(), kindMethod, func(m *ts.Node) {
			guards := byFamily{}
			if c := class(m); c != nil {
				p.collect(f, c, on, own, guards)
			}
			p.collect(f, m, on, own, guards)
			if len(guards) > 0 {
				out[f.file.Rel+":"+strconv.Itoa(line(m.ChildByFieldName("name")))] = guards
			}
		})
	}
	return out
}

// families are the kinds of annotation that the configuration turns on.
func (p *project) families() map[string]bool {
	on := map[string]bool{}
	for _, f := range p.files {
		each(f.tree.RootNode(), "class_declaration", func(c *ts.Node) {
			for _, a := range f.annotations(c) {
				flag := func(name string, def bool) {
					v := f.text(f.argument(a, name+"Enabled"))
					on[name] = on[name] || v == "true" || v == "" && def
				}
				switch a.name {
				case "EnableMethodSecurity", "EnableGlobalMethodSecurity":
					flag("prePost", a.name == "EnableMethodSecurity")
					flag("secured", false)
					flag("jsr250", false)
				case "EnableReactiveMethodSecurity":
					on["prePost"] = true
				}
			}
		})
	}
	for name, is := range on {
		if !is {
			delete(on, name)
		}
	}
	return on
}

// composed are the annotations of the project that carry one of the known ones, such as an @IsAdmin.
func (p *project) composed(on map[string]bool) map[string]byFamily {
	out := map[string]byFamily{}
	for _, f := range p.files {
		each(f.tree.RootNode(), "annotation_type_declaration", func(d *ts.Node) {
			guards := byFamily{}
			p.collect(f, d, on, nil, guards)
			if len(guards) > 0 {
				out[f.field(d, "name")] = guards
			}
		})
	}
	return out
}

func (p *project) collect(f *javaFile, decl *ts.Node, on map[string]bool, own map[string]byFamily, into byFamily) {
	for _, a := range f.annotations(decl) {
		if family := annotationFamily[a.name]; on[family] {
			into[family] = annotatedGuard{who: p.annotationAccess(f, decl, a), evidence: f.evidence(a.node)}
		}
		for family, g := range own[a.name] {
			into[family] = g
		}
	}
}

func (p *project) annotationAccess(f *javaFile, decl *ts.Node, a annotation) access {
	switch a.name {
	case "PermitAll":
		return access{kind: accessPublic}
	case "DenyAll":
		return guarded(guardNobody)
	}
	value := f.argument(a, "value")
	if value == nil {
		return access{}
	}
	owner := f.className(decl)
	if decl.Kind() != kindMethod {
		owner = f.field(decl, "name")
	}
	texts, ok := p.texts(expr{file: f, class: owner, node: value}, 0)
	switch {
	case !ok || len(texts) == 0:
		return access{}
	case a.name == "PreAuthorize":
		return expression(texts[0])
	case a.name == "RolesAllowed":
		return oneOf(guardRole, texts)
	case strings.HasPrefix(texts[0], "IS_AUTHENTICATED_ANONYMOUSLY"):
		return access{kind: accessPublic}
	case strings.HasPrefix(texts[0], "IS_AUTHENTICATED"):
		return guarded(guardSession)
	}
	return oneOf(guardAuthority, texts)
}
