package llm

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"sync"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

const schemaResource = "mem://bunji/llm/request-schema.json"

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

// thinking matches the reasoning that some local models write before the answer (Qwen3, DeepSeek-R1).
var thinking = regexp.MustCompile(`(?s)<think>.*?</think>`)

// extractJSON returns the JSON document of a model text. Models often add a Markdown code fence, a reasoning block or
// a sentence around it; the first document that is valid JSON is taken.
func extractJSON(text string) string {
	s := strings.TrimSpace(thinking.ReplaceAllString(text, ""))
	if i := strings.LastIndex(s, "</think>"); i >= 0 {
		s = strings.TrimSpace(s[i+len("</think>"):]) // the opening tag was cut
	}
	if json.Valid([]byte(s)) {
		return s
	}
	if fenced := unfenced(s); json.Valid([]byte(fenced)) {
		return fenced
	}
	for i, r := range s {
		if r != '{' && r != '[' {
			continue
		}
		var doc json.RawMessage
		if err := json.NewDecoder(strings.NewReader(s[i:])).Decode(&doc); err == nil {
			return string(doc)
		}
	}
	return s
}

// unfenced returns the content of the first Markdown code fence of s, or s.
func unfenced(s string) string {
	start := strings.Index(s, "```")
	if start < 0 {
		return s
	}
	rest := s[start+3:]
	if nl := strings.IndexByte(rest, '\n'); nl >= 0 {
		rest = rest[nl+1:]
	}
	if end := strings.Index(rest, "```"); end >= 0 {
		rest = rest[:end]
	}
	return strings.TrimSpace(rest)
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
