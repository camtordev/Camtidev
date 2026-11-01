package cli_test

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// validateAgainstSchema validates out against schemas/<name> of the repository.
func validateAgainstSchema(t *testing.T, name string, out []byte) {
	t.Helper()
	require.NoError(t, schemaError(t, name, out), "output does not match %s: %s", name, out)
}

// schemaError compiles schemas/<name> and returns the validation error of out. It skips with an
// explicit message only when the schema file does not exist yet (it is written by another module).
func schemaError(t *testing.T, name string, out []byte) error {
	t.Helper()
	path, err := filepath.Abs(filepath.Join("..", "..", "schemas", name))
	require.NoError(t, err)
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		t.Skipf("schemas/%s does not exist yet; JSON schema validation is pending", name)
	}
	schema, err := jsonschema.NewCompiler().Compile(path)
	require.NoError(t, err, "compile %s", name)

	instance, err := jsonschema.UnmarshalJSON(bytes.NewReader(out))
	require.NoError(t, err, "output is not valid JSON: %s", out)
	return schema.Validate(instance)
}

func TestSchemaCheckIsNotVacuous(t *testing.T) {
	for _, name := range []string{"status.schema.json", "cost.schema.json"} {
		t.Run("T-CLI-05.3 "+name+" rejects an invalid document", func(t *testing.T) {
			assert.Error(t, schemaError(t, name, []byte(`{"formatVersion": 1, "unexpected": true}`)))
		})
	}
}
