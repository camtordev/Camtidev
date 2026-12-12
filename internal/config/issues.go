package config

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
)

// Issue is one validation error, located in the file (CA-CLI-04.2).
type Issue struct {
	// Line is the 1-based line of the field in config.yml.
	Line int
	// Field is the dotted path of the field, e.g. budget.run_tokens; empty for the whole document.
	Field string
	// Message describes the problem in English, as reported by the schema validator.
	Message string
}

// String returns "line N, field F: message".
func (i Issue) String() string {
	if i.Field == "" {
		return fmt.Sprintf("line %d: %s", i.Line, i.Message)
	}
	return fmt.Sprintf("line %d, field %s: %s", i.Line, i.Field, i.Message)
}

// ValidationError lists every issue of an invalid configuration, sorted by line. It matches
// ErrInvalid with errors.Is.
type ValidationError struct {
	Issues []Issue
}

// Error returns the issues joined in one message.
func (e *ValidationError) Error() string {
	parts := make([]string, len(e.Issues))
	for i, issue := range e.Issues {
		parts[i] = issue.String()
	}
	return "config: invalid " + FileName + ": " + strings.Join(parts, "; ")
}

// Unwrap returns ErrInvalid.
func (e *ValidationError) Unwrap() error { return ErrInvalid }

func invalid(issues ...Issue) *ValidationError {
	slices.SortStableFunc(issues, func(a, b Issue) int {
		return cmp.Or(cmp.Compare(a.Line, b.Line), cmp.Compare(a.Field, b.Field))
	})
	return &ValidationError{Issues: issues}
}

// WarningKind classifies a warning.
type WarningKind string

// Warning kinds.
const (
	// WarningUnknownField is a field that the schema does not define (CA-CLI-04.3).
	WarningUnknownField WarningKind = "unknown_field"
	// WarningSecret is a value shaped like an API key, token or credential (CA-CLI-04.4).
	WarningSecret WarningKind = "secret"
)

// Warning is a problem that does not stop the run.
type Warning struct {
	Kind WarningKind
	// Field is the dotted path of the field.
	Field string
	// Line is the 1-based line of the field.
	Line int
}

// String returns an English description of the warning, for logs.
func (w Warning) String() string {
	if w.Kind == WarningSecret {
		return fmt.Sprintf("line %d, field %s: value looks like a secret; do not commit it", w.Line, w.Field)
	}
	return fmt.Sprintf("line %d: unknown field %s", w.Line, w.Field)
}

func sortWarnings(ws []Warning) {
	slices.SortStableFunc(ws, func(a, b Warning) int {
		return cmp.Or(cmp.Compare(a.Line, b.Line), cmp.Compare(a.Field, b.Field), cmp.Compare(a.Kind, b.Kind))
	})
}
