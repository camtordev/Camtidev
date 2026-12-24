package treesitter

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"

	ts "github.com/tree-sitter/go-tree-sitter"

	"github.com/camtordev/bunji/internal/analysis"
	"github.com/camtordev/bunji/internal/analysis/adapter"
	"github.com/camtordev/bunji/internal/model"
)

// file is one source file being read: its path relative to the project, its content and the hash of it.
type file struct {
	rel  string
	src  []byte
	hash string
}

func newFile(rel string, src []byte) file {
	sum := sha256.Sum256(src)
	return file{rel: rel, src: src, hash: "sha256:" + hex.EncodeToString(sum[:])}
}

// evidence is the code evidence of a node: the file and the line where the node starts (CA-ANA-04.2).
func (f file) evidence(n *ts.Node) model.Evidence {
	line := int(n.StartPosition().Row) + 1
	return model.Evidence{
		Kind: model.EvidenceCode, Ref: f.rel + ":" + itoa(line), Hash: f.hash, Excerpt: f.excerpt(line),
	}
}

func (f file) excerpt(line int) string {
	lines := strings.Split(string(f.src), "\n")
	if line < 1 || line > len(lines) {
		return ""
	}
	text := strings.TrimSpace(lines[line-1])
	if len(text) > 200 {
		text = text[:200]
	}
	return text
}

// binding is what a match gives the templates: the text of its captures, their nodes and the first one.
type binding struct {
	vars  map[string]string
	nodes map[string]*ts.Node
	first *ts.Node
}

// facts turns a binding into the facts of a query.
func facts(f file, a adapter.Adapter, q adapter.Query, b binding) []analysis.Fact {
	var out []analysis.Fact
	for _, spec := range q.Facts {
		out = append(out, fromSpec(f, a, spec, b)...)
	}
	return out
}

func fromSpec(f file, a adapter.Adapter, spec adapter.Fact, b binding) []analysis.Fact {
	for _, need := range spec.Needs {
		if _, ok := b.vars[need]; !ok {
			return nil
		}
	}
	node := b.first
	if n, ok := b.nodes[spec.Line]; ok && spec.Line != "" {
		node = n
	}
	var out []analysis.Fact
	for _, vars := range split(spec.Split, b.vars) {
		if spec.When != "" {
			if got, ok := render(spec.When, vars, a.Maps); !ok || got != spec.Is {
				continue
			}
		}
		out = append(out, build(f, a, spec, vars, node)...)
	}
	return out
}

// split returns the variables of every piece of s, or vars alone when there is nothing to cut.
func split(s *adapter.Split, vars map[string]string) []map[string]string {
	if s == nil {
		return []map[string]string{vars}
	}
	if _, ok := vars[s.If]; s.If != "" && !ok {
		return []map[string]string{vars}
	}
	var out []map[string]string
	for _, piece := range strings.Split(vars[s.Var], s.Sep) {
		if piece = strings.TrimSpace(piece); piece != "" {
			next := cloneVars(vars)
			next[s.Var] = piece
			out = append(out, next)
		}
	}
	return out
}

func build(f file, a adapter.Adapter, spec adapter.Fact, vars map[string]string, node *ts.Node) []analysis.Fact {
	subject, ok1 := render(spec.Subject, vars, a.Maps)
	predicate, ok2 := render(spec.Predicate, vars, a.Maps)
	value, ok3 := render(spec.Value, vars, a.Maps)
	if !ok1 || !ok2 || !ok3 || node == nil {
		return nil
	}
	ev := []model.Evidence{f.evidence(node)}
	out := []analysis.Fact{{
		Subject: subject, Predicate: predicate, Value: value, Origin: model.OriginStatic, Evidence: ev,
	}}
	if d := spec.Derive; d != nil {
		if got, ok := render("{"+strings.Trim(d.When, "{}")+"}", vars, a.Maps); ok && got == d.Is {
			out = append(out, analysis.Fact{Subject: subject, Predicate: d.Predicate, Value: d.Value,
				Origin: model.OriginStatic, Evidence: ev})
		}
	}
	return out
}

func cloneVars(vars map[string]string) map[string]string {
	out := make(map[string]string, len(vars))
	for k, v := range vars {
		out[k] = v
	}
	return out
}
