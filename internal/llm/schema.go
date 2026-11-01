package llm

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"sync"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

const schemaResource = "mem://camtidev/llm/request-schema.json"

// schemaCache compiles each distinct schema once.
type schemaCache struct {
	mu       sync.Mutex
	compiled map[string]*jsonschema.Schema
}

func newSchemaCache() *schemaCache {
	return &schemaCache{compiled: map[string]*jsonschema.Schema{}}
}

func (c *schemaCache) get(raw []byte) (*jsonschema.Schema, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if sch, ok := c.compiled[string(raw)]; ok {
		return sch, nil
	}
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidSchema, err)
	}
	compiler := jsonschema.NewCompiler()
	if err := compiler.AddResource(schemaResource, doc); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidSchema, err)
	}
	sch, err := compiler.Compile(schemaResource)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidSchema, err)
	}
	c.compiled[string(raw)] = sch
	return sch, nil
}

// validateOutput extracts the JSON document from the model text and validates it.
func validateOutput(sch *jsonschema.Schema, text string) (json.RawMessage, error) {
	doc := extractJSON(text)
	inst, err := jsonschema.UnmarshalJSON(strings.NewReader(doc))
	if err != nil {
		return nil, fmt.Errorf("answer is not JSON: %w", err)
	}
	if err := sch.Validate(inst); err != nil {
		return nil, fmt.Errorf("answer does not match the schema: %w", err)
	}
	return json.RawMessage(doc), nil
}

// extractJSON trims whitespace and one surrounding Markdown code fence, which models often add.
func extractJSON(text string) string {
	s := strings.TrimSpace(text)
	if !strings.HasPrefix(s, "```") || !strings.HasSuffix(s, "```") || len(s) < 6 {
		return s
	}
	s = strings.TrimSuffix(s[3:], "```")
	if nl := strings.IndexByte(s, '\n'); nl >= 0 {
		s = s[nl+1:]
	}
	return strings.TrimSpace(s)
}

// systemPrompt adds the schema instruction to the system prompt. Both adapters use it, so every
// provider, including local servers without native structured output, receives the same prompt.
func systemPrompt(call Call) string {
	if len(call.Schema) == 0 {
		return call.System
	}
	instruction := "Answer only with one JSON document, without any other text, that is valid against " +
		"this JSON Schema:\n" + string(call.Schema)
	if call.System == "" {
		return instruction
	}
	return call.System + "\n\n" + instruction
}
