// Package adapter loads the declarative adapters of the static analysis (HU-ANA-04): one folder per framework with
// an adapter.yaml and the tree-sitter queries (.scm) it names. An adapter says which files a query reads and how
// each capture becomes a fact; the code that runs it is in internal/analysis/treesitter. An adapter is data: a new
// framework of a supported language needs no recompilation.
package adapter
