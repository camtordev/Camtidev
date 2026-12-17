package model

import (
	"context"
	"errors"
)

// SchemaVersion is the semantic version of the model schema written by this package. A minor
// change only adds optional fields; a major one breaks compatibility (CA-MOD-01.3).
const SchemaVersion = "1.1.0"

// Sentinel errors of the package. Callers match them with errors.Is.
var (
	// ErrInvalid reports an artifact that does not satisfy the JSON Schema; see *ValidationError.
	ErrInvalid = errors.New("model: invalid artifact")
	// ErrIncompatibleVersion reports a model written with another major schema version.
	ErrIncompatibleVersion = errors.New("model: incompatible schema version")
	// ErrNoEvidence reports a fact without evidence or without a known origin (CA-MOD-02.1).
	ErrNoEvidence = errors.New("model: fact without evidence or origin")
	// ErrIntegrity reports an ID that does not match its natural key or a dangling reference.
	ErrIntegrity = errors.New("model: integrity violation")
	// ErrCollision reports two different natural keys with the same ID.
	ErrCollision = errors.New("model: ID collision")
	// ErrCorrupt reports a stored file whose hash differs from manifest.json.
	ErrCorrupt = errors.New("model: corrupt store")
	// ErrUnresolvedEvidence reports evidence that does not point to an existing resource.
	ErrUnresolvedEvidence = errors.New("model: unresolved evidence")
	// ErrNotFound reports an ID that is not in the model or belongs to a hidden screen.
	ErrNotFound = errors.New("model: not found")
	// ErrNoPath reports that no sequence of valid actions joins two states for a role.
	ErrNoPath = errors.New("model: no path")
)

// Builder reconciles the entities and claims of the sources into a model.
type Builder interface {
	// Build assigns IDs, reconciles the claims by source rank, records discrepancies, applies the
	// reconciled values to the entities and returns a valid model.
	Build(ctx context.Context, in Input) (*Model, error)
}

// Store persists a model as canonical JSON in a directory.
type Store interface {
	// Save validates the model and writes one file per collection plus manifest.json.
	Save(ctx context.Context, dir string, m *Model) error
	// Load reads, verifies and validates the model stored in dir.
	Load(ctx context.Context, dir string) (*Model, error)
}

// Query answers the questions of the agent about a model. Hidden screens never appear in its
// answers. The same query on the same model always returns the same result (CA-MOD-04.4).
type Query interface {
	// SearchFeatures finds visible screens and flows of a role by text in a language.
	SearchFeatures(text, role, lang string) []Feature
	// ShortestPath returns the shortest sequence of valid actions from one state to another for a
	// role, or ErrNoPath.
	ShortestPath(from, to, role string) (Path, error)
	// FieldDetail returns the type, requiredness, rules and messages of a field with evidence.
	FieldDetail(field string) (FieldDetail, error)
	// ScreenStatus returns the status and visibility of a screen.
	ScreenStatus(screen string) (ScreenStatus, error)
	// ElementLocators returns the locators of an element, by priority.
	ElementLocators(element string) ([]Locator, error)
}
