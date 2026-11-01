package config

import (
	"bytes"
	_ "embed" // The schema is embedded to validate without reading the repository at run time.
	"errors"
	"fmt"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/santhosh-tekuri/jsonschema/v6/kind"
)

// schemaJSON is a copy of schemas/config.schema.json; a test keeps both identical.
//
//go:embed config.schema.json
var schemaJSON []byte

// schemaURL names the embedded schema inside the compiler.
const schemaURL = "config.schema.json"

// Schema returns the JSON Schema of config.yml.
func Schema() []byte { return bytes.Clone(schemaJSON) }

// validate checks the instance against the schema. Unknown fields come back as warnings; any other
// failure is a *ValidationError with every issue.
func validate(doc *document) ([]Warning, error) {
	schema, err := compileSchema()
	if err != nil {
		return nil, err
	}
	err = schema.Validate(doc.instance)
	if err == nil {
		return nil, nil
	}
	var ve *jsonschema.ValidationError
	if !errors.As(err, &ve) {
		return nil, fmt.Errorf("config: validate: %w", err)
	}
	var c collector
	c.walk(doc, ve)
	if len(c.issues) > 0 {
		return nil, invalid(c.issues...)
	}
	return c.warnings, nil
}

func compileSchema() (*jsonschema.Schema, error) {
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(schemaJSON))
	if err != nil {
		return nil, fmt.Errorf("config: decode schema: %w", err)
	}
	c := jsonschema.NewCompiler()
	if err := c.AddResource(schemaURL, doc); err != nil {
		return nil, fmt.Errorf("config: load schema: %w", err)
	}
	schema, err := c.Compile(schemaURL)
	if err != nil {
		return nil, fmt.Errorf("config: compile schema: %w", err)
	}
	return schema, nil
}

// collector turns the leaves of a validation error tree into warnings and issues.
type collector struct {
	warnings []Warning
	issues   []Issue
}

func (c *collector) walk(doc *document, ve *jsonschema.ValidationError) {
	if len(ve.Causes) > 0 {
		for _, cause := range ve.Causes {
			c.walk(doc, cause)
		}
		return
	}
	path := ve.InstanceLocation
	switch k := ve.ErrorKind.(type) {
	case *kind.AdditionalProperties:
		for _, name := range k.Properties {
			field := appendPath(path, name)
			c.warnings = append(c.warnings, Warning{
				Kind: WarningUnknownField, Field: fieldName(doc, field), Line: doc.line(field),
			})
		}
	case *kind.Required:
		for _, name := range k.Missing {
			c.issues = append(c.issues, Issue{
				Line: doc.line(path), Field: fieldName(doc, appendPath(path, name)),
				Message: "required field is missing",
			})
		}
	default:
		c.issues = append(c.issues, Issue{Line: doc.line(path), Field: fieldName(doc, path), Message: leafMessage(ve)})
	}
}

// leafMessage drops the "at '<location>': " prefix of a leaf error: the issue already has the field.
func leafMessage(ve *jsonschema.ValidationError) string {
	msg := ve.Error()
	if _, after, ok := strings.Cut(msg, "': "); ok && strings.HasPrefix(msg, "at '") {
		return after
	}
	return msg
}
