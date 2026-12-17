package review

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"go.yaml.in/yaml/v3"

	"github.com/camtordev/bunji/internal/model"
)

// FileName is the name of the decisions file inside the .bunji folder of the repository.
const FileName = "review.yml"

// Version is the format version of the decisions file.
const Version = 1

// ErrInvalid is returned, wrapped in a *ValidationError, when the decisions file breaks its schema.
var ErrInvalid = errors.New("review: invalid decisions file")

// Decisions are the decisions of the dev, as stored in review.yml.
type Decisions struct {
	Version int                       `yaml:"version" json:"version"`
	Screens map[string]ScreenDecision `yaml:"screens,omitempty" json:"screens,omitempty"`
	Fields  map[string]TextsDecision  `yaml:"fields,omitempty" json:"fields,omitempty"`
	Flows   map[string]TextsDecision  `yaml:"flows,omitempty" json:"flows,omitempty"`
	Actions map[string]ActionDecision `yaml:"actions,omitempty" json:"actions,omitempty"`
	// Accepted are the IDs of pending items the dev reviewed and accepts as they are.
	Accepted []string `yaml:"accepted,omitempty" json:"accepted,omitempty"`
}

// ScreenDecision is what the dev decided about one screen.
type ScreenDecision struct {
	Visibility model.Visibility `yaml:"visibility,omitempty" json:"visibility,omitempty"`
	// Message is shown to the client in the replica and said by the agent (HU-REV-04).
	Message string          `yaml:"message,omitempty" json:"message,omitempty"`
	Texts   map[string]Text `yaml:"texts,omitempty" json:"texts,omitempty"`
}

// TextsDecision holds the edited texts of a field or a flow, per language code.
type TextsDecision struct {
	Texts map[string]Text `yaml:"texts" json:"texts"`
}

// ActionDecision is the message of the dev on one action (HU-REV-04).
type ActionDecision struct {
	Message string `yaml:"message" json:"message"`
}

// Text is one edited text in one language (HU-REV-02).
type Text struct {
	Description string `yaml:"description,omitempty" json:"description,omitempty"`
	Goal        string `yaml:"goal,omitempty" json:"goal,omitempty"`
	// EditedAgainst is the fingerprint of the element when the dev edited the text; a different
	// fingerprint later marks the edit for review (CA-REV-02.3).
	EditedAgainst string `yaml:"edited_against,omitempty" json:"edited_against,omitempty"`
}

// Path returns the decisions file of the repository at root.
func Path(root string) string { return filepath.Join(root, ".bunji", FileName) }

// New returns empty decisions.
func New() Decisions { return Decisions{Version: Version} }

// Load reads and validates the decisions file at path. A missing file gives empty decisions.
func Load(path string) (Decisions, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return New(), nil
	}
	if err != nil {
		return Decisions{}, fmt.Errorf("review: read %s: %w", path, err)
	}
	return Parse(data)
}

// Parse validates data against the schema and decodes it. Schema errors come back as a
// *ValidationError with the line and the field of each issue.
func Parse(data []byte) (Decisions, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return Decisions{}, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	if len(doc.Content) == 0 {
		return Decisions{}, &ValidationError{Issues: []Issue{{Line: 1, Message: "the file is empty"}}}
	}
	if err := validate(&doc); err != nil {
		return Decisions{}, err
	}
	d := New()
	if err := doc.Decode(&d); err != nil {
		return Decisions{}, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	return d, nil
}

// Encode returns the YAML of d with sorted keys and sets, so that the same decisions always give
// the same bytes (CA-REV-05.2). It fails when d breaks the schema.
func Encode(d Decisions) ([]byte, error) {
	d = d.normalized()
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(d); err != nil {
		return nil, fmt.Errorf("review: encode: %w", err)
	}
	if err := enc.Close(); err != nil {
		return nil, fmt.Errorf("review: encode: %w", err)
	}
	if _, err := Parse(buf.Bytes()); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// Save writes d at path, creating its folder.
func Save(path string, d Decisions) error {
	data, err := Encode(d)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return fmt.Errorf("review: create %s: %w", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return fmt.Errorf("review: write %s: %w", path, err)
	}
	return nil
}
