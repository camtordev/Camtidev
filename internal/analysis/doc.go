// Package analysis holds the contracts of the static analysis of a project: which technologies it uses, which
// database engines, which containers (HU-ANA-01), and later the facts of its routes and validations. The
// detectors live in subpackages and read declarative rules from adapters/ (ADR-013); this package imports no
// other domain module.
package analysis
