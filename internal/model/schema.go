package model

import (
	"bytes"
	_ "embed" // The schemas are embedded to validate without reading the repository at run time.
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/santhosh-tekuri/jsonschema/v6/kind"
)

// Copies of schemas/model/*.schema.json; a test keeps them identical.
var (
	//go:embed model.schema.json
	modelSchemaJSON []byte
	//go:embed manifest.schema.json
	manifestSchemaJSON []byte
	//go:embed evidence-index.schema.json
	indexSchemaJSON []byte
)

// Names of the schemas inside the compiler and in schemas/model.
const (
	modelSchemaName    = "model.schema.json"
	manifestSchemaName = "manifest.schema.json"
	indexSchemaName    = "evidence-index.schema.json"
)

// Schemas returns the JSON Schemas of the model by file name, as published in schemas/model.
func Schemas() map[string][]byte {
	return map[string][]byte{
		modelSchemaName:    bytes.Clone(modelSchemaJSON),
		manifestSchemaName: bytes.Clone(manifestSchemaJSON),
		indexSchemaName:    bytes.Clone(indexSchemaJSON),
	}
}

// Issue is one schema violation: the JSON pointer of the invalid field and what is wrong.
type Issue struct {
	Path    string
	Message string
}

// ValidationError lists every schema violation of an artifact (CA-MOD-01.1).
type ValidationError struct {
	// Artifact is the file or document that was validated.
	Artifact string
	Issues   []Issue
}

// Error lists the artifact and each invalid field path.
func (e *ValidationError) Error() string {
	parts := make([]string, len(e.Issues))
	for i, is := range e.Issues {
		parts[i] = is.Path + ": " + is.Message
	}
	return fmt.Sprintf("%v: %s: %s", ErrInvalid, e.Artifact, strings.Join(parts, "; "))
}

// Unwrap returns ErrInvalid.
func (e *ValidationError) Unwrap() error { return ErrInvalid }

// validator holds the compiled schemas.
type validator struct {
	model    *jsonschema.Schema
	manifest *jsonschema.Schema
	index    *jsonschema.Schema
	compiler *jsonschema.Compiler
}

func newValidator() (*validator, error) {
	c := jsonschema.NewCompiler()
	for name, raw := range map[string][]byte{
		modelSchemaName: modelSchemaJSON, manifestSchemaName: manifestSchemaJSON, indexSchemaName: indexSchemaJSON,
	} {
		doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
		if err != nil {
			return nil, fmt.Errorf("model: decode schema %s: %w", name, err)
		}
		if err := c.AddResource(name, doc); err != nil {
			return nil, fmt.Errorf("model: load schema %s: %w", name, err)
		}
	}
	v := &validator{compiler: c}
	var err error
	if v.model, err = c.Compile(modelSchemaName); err != nil {
		return nil, fmt.Errorf("model: compile schema: %w", err)
	}
	if v.manifest, err = c.Compile(manifestSchemaName); err != nil {
		return nil, fmt.Errorf("model: compile manifest schema: %w", err)
	}
	if v.index, err = c.Compile(indexSchemaName); err != nil {
		return nil, fmt.Errorf("model: compile index schema: %w", err)
	}
	return v, nil
}

// collection compiles the schema of one collection file.
func (v *validator) collection(name string) (*jsonschema.Schema, error) {
	s, err := v.compiler.Compile(modelSchemaName + "#/properties/" + name)
	if err != nil {
		return nil, fmt.Errorf("model: compile schema of %s: %w", name, err)
	}
	return s, nil
}

// check validates JSON bytes against a schema; prefix is prepended to every instance path.
func check(s *jsonschema.Schema, artifact, prefix string, data []byte) error {
	inst, err := jsonschema.UnmarshalJSON(bytes.NewReader(data))
	if err != nil {
		return &ValidationError{Artifact: artifact, Issues: []Issue{{Path: prefix, Message: err.Error()}}}
	}
	err = s.Validate(inst)
	if err == nil {
		return nil
	}
	var ve *jsonschema.ValidationError
	if !errors.As(err, &ve) {
		return fmt.Errorf("model: validate %s: %w", artifact, err)
	}
	out := &ValidationError{Artifact: artifact}
	collectIssues(out, prefix, ve)
	return out
}

func collectIssues(out *ValidationError, prefix string, ve *jsonschema.ValidationError) {
	if len(ve.Causes) > 0 {
		for _, cause := range ve.Causes {
			collectIssues(out, prefix, cause)
		}
		return
	}
	loc := slices.Concat(splitPointer(prefix), ve.InstanceLocation)
	if req, ok := ve.ErrorKind.(*kind.Required); ok {
		for _, name := range req.Missing {
			path := pointer(append(slices.Clone(loc), name))
			out.Issues = append(out.Issues, Issue{Path: path, Message: "required field is missing"})
		}
		return
	}
	msg := ve.Error()
	if _, after, ok := strings.Cut(msg, "': "); ok && strings.HasPrefix(msg, "at '") {
		msg = after
	}
	out.Issues = append(out.Issues, Issue{Path: pointer(loc), Message: msg})
}

func splitPointer(p string) []string {
	if p == "" {
		return nil
	}
	return strings.Split(strings.TrimPrefix(p, "/"), "/")
}

func pointer(parts []string) string { return "/" + strings.Join(parts, "/") }
