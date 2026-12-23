package recipe

import (
	"bytes"
	_ "embed" // The schema is embedded to validate without reading the repository at run time.
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"go.yaml.in/yaml/v3"
)

// schemaJSON is a copy of schemas/recipe.schema.json; a test keeps both identical.
//
//go:embed recipe.schema.json
var schemaJSON []byte

// schemaURL names the embedded schema inside the compiler.
const schemaURL = "recipe.schema.json"

// Schema returns the JSON Schema of recipe.yml.
func Schema() []byte { return bytes.Clone(schemaJSON) }

// Parse validates data against the schema and decodes it.
func Parse(data []byte) (Recipe, error) {
	var instance any
	if err := yaml.Unmarshal(data, &instance); err != nil {
		return Recipe{}, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	if err := validate(instance); err != nil {
		return Recipe{}, err
	}
	var r Recipe
	if err := yaml.Unmarshal(data, &r); err != nil {
		return Recipe{}, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	return r, nil
}

// Load reads and validates the recipe at path. A missing file fails with fs.ErrNotExist.
func Load(path string) (Recipe, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Recipe{}, fmt.Errorf("recipe: %s: %w", path, err)
	}
	if err != nil {
		return Recipe{}, fmt.Errorf("%w: %w", ErrRead, err)
	}
	r, err := Parse(data)
	if err != nil {
		return Recipe{}, fmt.Errorf("%s: %w", path, err)
	}
	return r, nil
}

// Encode validates r and returns it as YAML.
func Encode(r Recipe) ([]byte, error) {
	r.Version = FormatVersion
	data, err := yaml.Marshal(r)
	if err != nil {
		return nil, fmt.Errorf("recipe: encode: %w", err)
	}
	if _, err := Parse(data); err != nil {
		return nil, err
	}
	return data, nil
}

// Save validates r and writes it to path, creating the parent directory.
func Save(path string, r Recipe) error {
	data, err := Encode(r)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return fmt.Errorf("recipe: create dir: %w", err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return fmt.Errorf("recipe: write %s: %w", path, err)
	}
	return nil
}

// Check returns ErrStale when the recipe was saved with other dependency files than lockHash. A recipe without a
// lock hash was written by the dev, not saved by a run, so nothing says it is stale (CA-EJE-05.4).
func Check(r Recipe, lockHash string) error {
	if r.LockHash != "" && r.LockHash != lockHash {
		return fmt.Errorf("%w: saved %q, current %q", ErrStale, r.LockHash, lockHash)
	}
	return nil
}

func validate(instance any) error {
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(schemaJSON))
	if err != nil {
		return fmt.Errorf("recipe: decode schema: %w", err)
	}
	c := jsonschema.NewCompiler()
	if err := c.AddResource(schemaURL, doc); err != nil {
		return fmt.Errorf("recipe: load schema: %w", err)
	}
	schema, err := c.Compile(schemaURL)
	if err != nil {
		return fmt.Errorf("recipe: compile schema: %w", err)
	}
	if err := schema.Validate(toJSONTypes(instance)); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	return nil
}

// toJSONTypes converts YAML-decoded values to the types the validator expects (map[string]any and
// float or integer numbers stay as they are; YAML maps with non-string keys become string keys).
func toJSONTypes(v any) any {
	switch t := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, val := range t {
			out[k] = toJSONTypes(val)
		}
		return out
	case map[any]any:
		out := make(map[string]any, len(t))
		for k, val := range t {
			out[fmt.Sprint(k)] = toJSONTypes(val)
		}
		return out
	case []any:
		out := make([]any, len(t))
		for i, val := range t {
			out[i] = toJSONTypes(val)
		}
		return out
	default:
		return v
	}
}
