// Package archtest verifies the architecture rules of the Camtidev module that
// golangci-lint cannot express.
//
// It checks two families of rules from the specification:
//
//   - Dependency rules ("Arquitectura de código"): which domain modules each
//     package may import, evaluated over the package graph reported by
//     `go list`.
//   - The 500-line limit ("Reglas de código") for .ts, .tsx, .yaml and .yml
//     files, which revive only enforces for Go sources.
//
// The checks are pure functions over a package graph or a file list, so each
// rule is proven with synthetic inputs; the package tests also run them over
// the real repository.
package archtest
