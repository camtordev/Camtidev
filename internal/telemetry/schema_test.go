package telemetry_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/camtidev/internal/telemetry"
)

func compileCostSchema(t *testing.T) *jsonschema.Schema {
	t.Helper()
	path := filepath.Join("..", "..", "schemas", "cost.schema.json")
	raw, err := os.ReadFile(path)
	require.NoError(t, err)
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	require.NoError(t, err)
	c := jsonschema.NewCompiler()
	c.DefaultDraft(jsonschema.Draft2020)
	require.NoError(t, c.AddResource("cost.schema.json", doc))
	schema, err := c.Compile("cost.schema.json")
	require.NoError(t, err)
	return schema
}

func validateJSON(t *testing.T, schema *jsonschema.Schema, data []byte) error {
	t.Helper()
	inst, err := jsonschema.UnmarshalJSON(bytes.NewReader(data))
	require.NoError(t, err)
	return schema.Validate(inst)
}

func TestOBS02_CostJSONSchema(t *testing.T) {
	schema := compileCostSchema(t)
	tests := []struct {
		name  string
		data  func(t *testing.T) []byte
		valid bool
	}{
		{
			name: "T-OBS-02.2 cost report JSON validates against its schema",
			data: func(t *testing.T) []byte {
				b, err := json.Marshal(telemetry.Aggregate(syntheticRecords()))
				require.NoError(t, err)
				return b
			},
			valid: true,
		},
		{
			name: "extra empty report validates",
			data: func(t *testing.T) []byte {
				b, err := json.Marshal(telemetry.Aggregate(nil))
				require.NoError(t, err)
				return b
			},
			valid: true,
		},
		{
			name: "extra report without total is rejected",
			data: func(*testing.T) []byte {
				return []byte(`{"formatVersion":1,"byStage":{},"bySession":{},"byDay":{}}`)
			},
			valid: false,
		},
		{
			name: "extra day key that is not a date is rejected",
			data: func(*testing.T) []byte {
				return []byte(`{"formatVersion":1,"total":{"calls":0,"inputTokens":0,"outputTokens":0,"costUsd":0},` +
					`"byStage":{},"bySession":{},"byDay":{"yesterday":` +
					`{"calls":0,"inputTokens":0,"outputTokens":0,"costUsd":0}}}`)
			},
			valid: false,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := validateJSON(t, schema, tc.data(t))
			if tc.valid {
				assert.NoError(t, err)
			} else {
				assert.Error(t, err)
			}
		})
	}
}
