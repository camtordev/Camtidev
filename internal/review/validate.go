package review

import (
	"bytes"
	_ "embed" // The schema is embedded to validate without reading the repository at run time.
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"go.yaml.in/yaml/v3"
)

// schemaJSON is a copy of schemas/review.schema.json; a test keeps both identical.
//
//go:embed review.schema.json
var schemaJSON []byte

// schemaURL names the embedded schema inside the compiler.
const schemaURL = "review.schema.json"

// Schema returns the JSON Schema of review.yml.
func Schema() []byte { return bytes.Clone(schemaJSON) }

// Issue is one schema violation, with the line of the file and the path of the field.
type Issue struct {
	Line    int    `json:"line"`
	Field   string `json:"field,omitempty"`
	Message string `json:"message"`
}

// ValidationError lists every schema violation of a decisions file.
type ValidationError struct {
	Issues []Issue
}

// Error lists the issues as "line N, field: message".
func (e *ValidationError) Error() string {
	parts := make([]string, len(e.Issues))
	for i, is := range e.Issues {
		if is.Field == "" {
			parts[i] = fmt.Sprintf("line %d: %s", is.Line, is.Message)
			continue
		}
		parts[i] = fmt.Sprintf("line %d, %s: %s", is.Line, is.Field, is.Message)
	}
	return "review: invalid " + FileName + ": " + strings.Join(parts, "; ")
}

// Unwrap makes errors.Is(err, ErrInvalid) true.
func (e *ValidationError) Unwrap() error { return ErrInvalid }

// validate checks the YAML document against the schema.
func validate(doc *yaml.Node) error {
	var generic any
	if err := doc.Decode(&generic); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	raw, err := json.Marshal(generic)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	instance, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		return fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	schema, err := compileSchema()
	if err != nil {
		return err
	}
	err = schema.Validate(instance)
	if err == nil {
		return nil
	}
	var ve *jsonschema.ValidationError
	if !errors.As(err, &ve) {
		return fmt.Errorf("review: validate: %w", err)
	}
	out := &ValidationError{}
	collect(out, doc, ve)
	return out
}

func compileSchema() (*jsonschema.Schema, error) {
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(schemaJSON))
	if err != nil {
		return nil, fmt.Errorf("review: decode schema: %w", err)
	}
	c := jsonschema.NewCompiler()
	if err := c.AddResource(schemaURL, doc); err != nil {
		return nil, fmt.Errorf("review: load schema: %w", err)
	}
	schema, err := c.Compile(schemaURL)
	if err != nil {
		return nil, fmt.Errorf("review: compile schema: %w", err)
	}
	return schema, nil
}

// collect turns the leaves of the error tree into issues located in the document.
func collect(out *ValidationError, doc *yaml.Node, ve *jsonschema.ValidationError) {
	if len(ve.Causes) > 0 {
		for _, cause := range ve.Causes {
			collect(out, doc, cause)
		}
		return
	}
	out.Issues = append(out.Issues, Issue{Line: lineOf(doc, ve.InstanceLocation),
		Field: strings.Join(ve.InstanceLocation, "."), Message: leafMessage(ve)})
}

// leafMessage is the message of one violation without its location, which the issue already holds.
func leafMessage(ve *jsonschema.ValidationError) string {
	msg := ve.Error()
	if _, after, ok := strings.Cut(msg, "': "); ok && strings.HasPrefix(msg, "at '") {
		return after
	}
	return msg
}

// lineOf returns the line of the deepest node of path found in the document.
func lineOf(doc *yaml.Node, path []string) int {
	node := doc
	if node.Kind == yaml.DocumentNode && len(node.Content) > 0 {
		node = node.Content[0]
	}
	line := node.Line
	for _, tok := range path {
		next := child(node, tok)
		if next == nil {
			break
		}
		node = next
		line = node.Line
	}
	return line
}

// child returns the value of key tok in a mapping or the item tok of a sequence.
func child(node *yaml.Node, tok string) *yaml.Node {
	switch node.Kind {
	case yaml.MappingNode:
		for i := 0; i+1 < len(node.Content); i += 2 {
			if node.Content[i].Value == tok {
				return node.Content[i+1]
			}
		}
	case yaml.SequenceNode:
		var idx int
		if _, err := fmt.Sscanf(tok, "%d", &idx); err == nil && idx >= 0 && idx < len(node.Content) {
			return node.Content[idx]
		}
	}
	return nil
}
