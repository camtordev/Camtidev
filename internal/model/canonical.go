package model

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// isSetKey reports whether the string list named key is a set, whose canonical form is sorted.
// Other lists, such as the transitions of a flow or the options of a field, keep their order.
func isSetKey(key string) bool {
	switch key {
	case "roles", "rules", "facts", "evidence":
		return true
	default:
		return false
	}
}

// Encode returns the canonical JSON of the whole model, validated against the schema: sorted keys,
// collections sorted by ID, UTF-8, LF and no timestamps (CA-MOD-05.1).
func Encode(m *Model) ([]byte, error) {
	v, err := newValidator()
	if err != nil {
		return nil, err
	}
	data, err := canonicalJSON(m)
	if err != nil {
		return nil, err
	}
	if err := check(v.model, "model", "", data); err != nil {
		return nil, err
	}
	return data, nil
}

// Decode reads a whole model document: it checks the schema version first (CA-MOD-01.3), then the
// schema and the integrity of IDs and references.
func Decode(data []byte) (*Model, error) {
	v, err := newValidator()
	if err != nil {
		return nil, err
	}
	if err := checkVersionOf(data); err != nil {
		return nil, err
	}
	if err := check(v.model, "model", "", data); err != nil {
		return nil, err
	}
	var m Model
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("model: decode: %w", err)
	}
	if err := CheckIntegrity(&m); err != nil {
		return nil, err
	}
	return &m, nil
}

// canonicalJSON encodes v with sorted keys, sorted collections and sets, two-space indentation and
// a final LF. A nil collection is written as an empty list.
func canonicalJSON(v any) ([]byte, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, fmt.Errorf("model: encode: %w", err)
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var generic any
	if err := dec.Decode(&generic); err != nil {
		return nil, fmt.Errorf("model: encode: %w", err)
	}
	generic = canonicalize("", generic, true)
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(generic); err != nil {
		return nil, fmt.Errorf("model: encode: %w", err)
	}
	return buf.Bytes(), nil
}

// canonicalize sorts the collections by ID and the sets; key is the name of v in its parent. A
// nil collection (root is true) becomes an empty list; any other null stays for the schema.
func canonicalize(key string, v any, root bool) any {
	switch t := v.(type) {
	case nil:
		if root {
			return []any{}
		}
		return nil
	case map[string]any:
		for k, child := range t {
			t[k] = canonicalize(k, child, root && isCollection(k))
		}
		return t
	case []any:
		for i, child := range t {
			t[i] = canonicalize("", child, false)
		}
		sortList(key, t)
		return t
	default:
		return v
	}
}

// sortList sorts objects with an "id" by ID, and string lists named in setKeys.
func sortList(key string, list []any) {
	if len(list) == 0 {
		return
	}
	if _, ok := list[0].(map[string]any); ok {
		if _, hasID := list[0].(map[string]any)["id"]; hasID {
			slices.SortStableFunc(list, func(a, b any) int { return strings.Compare(idOf(a), idOf(b)) })
		}
		return
	}
	if isSetKey(key) {
		slices.SortStableFunc(list, func(a, b any) int { return strings.Compare(textOf(a), textOf(b)) })
	}
}

func idOf(v any) string {
	if m, ok := v.(map[string]any); ok {
		return textOf(m["id"])
	}
	return ""
}

func textOf(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case json.Number:
		return t.String()
	default:
		return ""
	}
}

// semver is a parsed semantic version.
type semver struct{ major, minor, patch int }

func parseSemver(s string) (semver, error) {
	parts := strings.Split(s, ".")
	if len(parts) != 3 {
		return semver{}, fmt.Errorf("%w: %q is not MAJOR.MINOR.PATCH", ErrIncompatibleVersion, s)
	}
	var n [3]int
	for i, p := range parts {
		v, err := strconv.Atoi(p)
		if err != nil || v < 0 {
			return semver{}, fmt.Errorf("%w: %q is not MAJOR.MINOR.PATCH", ErrIncompatibleVersion, s)
		}
		n[i] = v
	}
	return semver{n[0], n[1], n[2]}, nil
}

// CheckVersion accepts a schema version with the same major version as SchemaVersion: a newer
// minor only adds optional fields. Any other major version is incompatible (CA-MOD-01.3).
func CheckVersion(version string) error {
	got, err := parseSemver(version)
	if err != nil {
		return err
	}
	want, err := parseSemver(SchemaVersion)
	if err != nil {
		return err
	}
	if got.major != want.major {
		return fmt.Errorf("%w: model written with schema %s, this reader supports %d.x", ErrIncompatibleVersion,
			version, want.major)
	}
	return nil
}

// checkVersionOf reads only schema_version from a JSON document and checks it.
func checkVersionOf(data []byte) error {
	var head struct {
		SchemaVersion *string `json:"schema_version"`
	}
	if err := json.Unmarshal(data, &head); err != nil {
		return &ValidationError{Artifact: "model", Issues: []Issue{{Path: "/", Message: err.Error()}}}
	}
	if head.SchemaVersion == nil {
		return &ValidationError{Artifact: "model", Issues: []Issue{
			{Path: "/schema_version", Message: "required field is missing"},
		}}
	}
	return CheckVersion(*head.SchemaVersion)
}

// isCollection reports whether name is the JSON name of a collection of the model.
func isCollection(name string) bool {
	return slices.Contains(collectionNames(), name)
}

// collectionNames returns the JSON names of the collections, in file order.
func collectionNames() []string {
	return []string{
		"components", "roles", "screens", "states", "elements", "fields", "rules", "actions",
		"transitions", "flows", "integrations", "evidence", "facts", "discrepancies",
	}
}
