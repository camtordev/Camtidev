package treesitter

import (
	"fmt"

	ts "github.com/tree-sitter/go-tree-sitter"
	java "github.com/tree-sitter/tree-sitter-java/bindings/go"
	js "github.com/tree-sitter/tree-sitter-javascript/bindings/go"
	php "github.com/tree-sitter/tree-sitter-php/bindings/go"
	typescript "github.com/tree-sitter/tree-sitter-typescript/bindings/go"
)

// grammars are the languages compiled into the binary. A framework of one of them needs no recompilation; a new
// language does (the limit of HU-ANA-06).
func grammars() map[string]*ts.Language {
	return map[string]*ts.Language{
		"php":        ts.NewLanguage(php.LanguagePHP()),
		"java":       ts.NewLanguage(java.Language()),
		"javascript": ts.NewLanguage(js.Language()),
		"typescript": ts.NewLanguage(typescript.LanguageTypescript()),
		"tsx":        ts.NewLanguage(typescript.LanguageTSX()),
	}
}

// parse parses source with the language; the tree must be closed by the caller.
func parse(lang *ts.Language, source []byte) (*ts.Tree, error) {
	p := ts.NewParser()
	defer p.Close()
	if err := p.SetLanguage(lang); err != nil {
		return nil, fmt.Errorf("treesitter: set language: %w", err)
	}
	tree := p.Parse(source, nil)
	if tree == nil {
		return nil, fmt.Errorf("treesitter: parse failed")
	}
	return tree, nil
}

// firstError returns the 1-based line of the first syntax error of the tree, or 0 when there is none.
func firstError(root *ts.Node) int {
	if !root.HasError() {
		return 0
	}
	var find func(n *ts.Node) int
	find = func(n *ts.Node) int {
		if n.IsError() || n.IsMissing() {
			return int(n.StartPosition().Row) + 1
		}
		for i := uint(0); i < n.ChildCount(); i++ {
			if n.Child(i).HasError() {
				if line := find(n.Child(i)); line > 0 {
					return line
				}
			}
		}
		return 0
	}
	if line := find(root); line > 0 {
		return line
	}
	return 1
}
