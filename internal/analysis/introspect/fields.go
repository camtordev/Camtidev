package introspect

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/camtordev/bunji/internal/analysis"
	"github.com/camtordev/bunji/internal/model"
)

// fieldsMarker starts the line of the fields in the output of an introspection script; the line is optional.
const fieldsMarker = "BUNJI_FIELDS "

// Kinds of the scopes of a field.
const (
	// kindEntity is an attribute of a data model; any other scope is a form.
	kindEntity = "entity"
)

// FieldRule is a validation rule of a declared field, in the vocabulary of the model.
type FieldRule struct {
	Kind   string   `json:"kind"`
	Params []string `json:"params,omitempty"`
}

// Field is a field that a form, or a data model, of the running application declares.
type Field struct {
	// Scope is the form or the model that has the field.
	Scope string `json:"scope"`
	// Kind is "form" or "entity".
	Kind string `json:"kind"`
	Name string `json:"name"`
	// Type is the type of its input, or "".
	Type  string      `json:"type,omitempty"`
	Label string      `json:"label,omitempty"`
	Rules []FieldRule `json:"rules,omitempty"`
}

// ParseFields reads the fields that an introspection script printed, or none. A field without a name or a scope and a
// rule outside the vocabulary are left out: the rest is still true.
func ParseFields(output string) ([]Field, error) {
	i := strings.LastIndex(output, fieldsMarker)
	if i < 0 {
		return nil, nil
	}
	line, _, _ := strings.Cut(output[i+len(fieldsMarker):], "\n")
	var fields []Field
	if err := json.Unmarshal([]byte(line), &fields); err != nil {
		return nil, fmt.Errorf("introspect: decode the fields: %w", err)
	}
	fields = slices.DeleteFunc(fields, func(f Field) bool { return f.Scope == "" || f.Name == "" })
	for i := range fields {
		fields[i].Rules = slices.DeleteFunc(fields[i].Rules, func(r FieldRule) bool {
			return !model.RuleKind(r.Kind).Valid() || (r.Kind == string(model.RuleCustom) && len(r.Params) == 0)
		})
	}
	return fields, nil
}

// scopeName is a scope as the subject of a fact has it: the name of the field starts after the first dot.
func scopeName(scope string) string { return strings.ReplaceAll(scope, ".", ":") }

// fieldsOutput writes the fields one per line, so each fact points to the line of its field.
func fieldsOutput(component string, fields []Field) (Output, error) {
	var b strings.Builder
	b.WriteString("[\n")
	for i, f := range fields {
		data, err := json.Marshal(f)
		if err != nil {
			return Output{}, fmt.Errorf("introspect: encode field %s.%s: %w", f.Scope, f.Name, err)
		}
		b.WriteString("  " + string(data))
		if i < len(fields)-1 {
			b.WriteString(",")
		}
		b.WriteString("\n")
	}
	b.WriteString("]\n")
	return Output{Name: EvidenceFolder + "/" + component + "-fields.json", Data: []byte(b.String())}, nil
}

// fieldFacts turns the fields into facts with origin introspection; the field on index i is on line i+2.
func fieldFacts(fields []Field, out Output) []analysis.Fact {
	sum := sha256.Sum256(out.Data)
	hash := "sha256:" + hex.EncodeToString(sum[:])
	lines := strings.Split(string(out.Data), "\n")
	var facts []analysis.Fact
	for i, f := range fields {
		ev := []model.Evidence{{Kind: model.EvidenceIntrospection, Ref: out.Name + ":" + strconv.Itoa(i+2),
			Hash: hash, Excerpt: excerpt(strings.TrimSpace(lines[i+1]))}}
		prefix := analysis.FieldPrefix
		switch f.Kind {
		case kindEntity:
			prefix = analysis.EntityPrefix
		case kindTable:
			prefix = analysis.TablePrefix
		}
		add := func(predicate, value string) {
			facts = append(facts, analysis.Fact{Subject: prefix + scopeName(f.Scope) + "." + f.Name,
				Predicate: predicate, Value: value, Origin: model.OriginIntrospection, Evidence: ev})
		}
		add(analysis.PredicateField, f.Type)
		for _, r := range f.Rules {
			add("rule:"+r.Kind, strings.Join(r.Params, ","))
		}
	}
	return facts
}
