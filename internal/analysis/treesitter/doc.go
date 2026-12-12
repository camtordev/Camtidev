// Package treesitter runs the declarative adapters of internal/analysis/adapter over the source of a project with
// tree-sitter (ADR-008, HU-ANA-04). It parses PHP, Java and JavaScript with the compiled grammars, applies each
// adapter's queries to the files it names and turns every match into a fact with its file and line. A file that
// does not parse is reported and skipped.
package treesitter
