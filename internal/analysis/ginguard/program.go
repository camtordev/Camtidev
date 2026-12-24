package ginguard

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path"
	"regexp"
	"strconv"
	"strings"

	"github.com/camtordev/bunji/internal/analysis/codefile"
)

// ginPath is the import path of Gin.
const ginPath = "github.com/gin-gonic/gin"

var moduleLine = regexp.MustCompile(`(?m)^module\s+"?([^\s"]+)`)

// program is the source of the project, by package folder.
type program struct {
	fset *token.FileSet
	pkgs map[string]*pkg
	// order are the folders of pkgs in path order.
	order []string
	// modules are the folders of the go.mod files by module path.
	modules map[string]string
	// methods are the methods of every type by name, for the calls through an interface.
	methods map[string][]*function
}

// pkg is one package: its declarations by name. The methods are in funcs as "Type.Name".
type pkg struct {
	name    string
	funcs   map[string]*function
	order   []*function
	structs map[string]*structDecl
	vars    map[string]varDecl
	// globals are the values of the package variables read so far.
	globals map[string]value
}

// source is one parsed file with the import path of each name it imports.
type source struct {
	file    *codefile.File
	pkg     *pkg
	imports map[string]string
}

// function is a declared function or method.
type function struct {
	decl *ast.FuncDecl
	src  *source
	// recv is the name of the type of a method.
	recv string
}

type structDecl struct {
	typ *ast.StructType
	src *source
}

// varDecl is the initial value of a package variable or constant.
type varDecl struct {
	expr ast.Expr
	src  *source
}

func newProgram(files []*codefile.File) *program {
	p := &program{fset: token.NewFileSet(), pkgs: map[string]*pkg{}, modules: map[string]string{},
		methods: map[string][]*function{}}
	for _, f := range files {
		if path.Base(f.Rel) == "go.mod" {
			if m := moduleLine.FindSubmatch(f.Src); m != nil {
				p.modules[string(m[1])] = path.Dir(f.Rel)
			}
			continue
		}
		p.add(f)
	}
	return p
}

// add parses a file into its package.
func (p *program) add(f *codefile.File) {
	parsed, err := parser.ParseFile(p.fset, f.Rel, f.Src, parser.SkipObjectResolution)
	if err != nil {
		return
	}
	dir := path.Dir(f.Rel)
	k := p.pkgs[dir]
	if k == nil {
		k = &pkg{name: parsed.Name.Name, funcs: map[string]*function{}, structs: map[string]*structDecl{},
			vars: map[string]varDecl{}, globals: map[string]value{}}
		p.pkgs[dir] = k
		p.order = append(p.order, dir)
	}
	src := &source{file: f, pkg: k, imports: map[string]string{}}
	for _, imp := range parsed.Imports {
		target, err := strconv.Unquote(imp.Path.Value)
		if err != nil {
			continue
		}
		name := importName(target)
		if imp.Name != nil {
			name = imp.Name.Name
		}
		src.imports[name] = target
	}
	for _, d := range parsed.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
			p.addFunc(k, &function{decl: d, src: src})
		case *ast.GenDecl:
			for _, s := range d.Specs {
				k.addSpec(s, src)
			}
		}
	}
}

func (p *program) addFunc(k *pkg, f *function) {
	if f.decl.Body == nil {
		return
	}
	name := f.decl.Name.Name
	if f.decl.Recv != nil && len(f.decl.Recv.List) == 1 {
		f.recv = typeName(f.decl.Recv.List[0].Type)
		p.methods[name] = append(p.methods[name], f)
		name = f.recv + "." + name
	}
	if _, twice := k.funcs[name]; !twice {
		k.funcs[name] = f
	}
	k.order = append(k.order, f)
}

func (k *pkg) addSpec(spec ast.Spec, src *source) {
	switch s := spec.(type) {
	case *ast.TypeSpec:
		if t, ok := s.Type.(*ast.StructType); ok {
			k.structs[s.Name.Name] = &structDecl{typ: t, src: src}
		}
	case *ast.ValueSpec:
		for i, n := range s.Names {
			if i < len(s.Values) {
				k.vars[n.Name] = varDecl{expr: s.Values[i], src: src}
			}
		}
	}
}

// importName is the usual name of the package of an import path: the last element that is not a version.
func importName(target string) string {
	base := path.Base(target)
	if len(base) > 1 && base[0] == 'v' && strings.Trim(base[1:], "0123456789") == "" {
		base = path.Base(path.Dir(target))
	}
	return base
}

// imported returns the package of the project with an import path, or nil when it is a library.
func (p *program) imported(target string) *pkg {
	for module, dir := range p.modules {
		if rest, ok := strings.CutPrefix(target, module); ok && (rest == "" || rest[0] == '/') {
			if k := p.pkgs[path.Join(dir, rest)]; k != nil {
				return k
			}
		}
	}
	return nil
}

// typeName is the name of a type without its pointer and its parameters, or "".
func typeName(t ast.Expr) string {
	switch t := t.(type) {
	case *ast.Ident:
		return t.Name
	case *ast.StarExpr:
		return typeName(t.X)
	case *ast.IndexExpr:
		return typeName(t.X)
	case *ast.IndexListExpr:
		return typeName(t.X)
	}
	return ""
}

// structOf resolves a type written in src to a struct of the project, or nil.
func (p *program) structOf(t ast.Expr, src *source) *structDecl {
	if star, ok := t.(*ast.StarExpr); ok {
		t = star.X
	}
	if sel, ok := t.(*ast.SelectorExpr); ok {
		if x, ok := sel.X.(*ast.Ident); ok {
			if k := p.imported(src.imports[x.Name]); k != nil {
				return k.structs[sel.Sel.Name]
			}
		}
		return nil
	}
	return src.pkg.structs[typeName(t)]
}
