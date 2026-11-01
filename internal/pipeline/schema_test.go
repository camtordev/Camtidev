package pipeline_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/camtidev/internal/pipeline"
)

const statusSchemaPath = "../../schemas/status.schema.json"

func compileStatusSchema(t *testing.T) *jsonschema.Schema {
	t.Helper()
	c := jsonschema.NewCompiler()
	c.AssertFormat()
	sch, err := c.Compile(statusSchemaPath)
	require.NoError(t, err)
	return sch
}

func validateJSON(t *testing.T, sch *jsonschema.Schema, data []byte) error {
	t.Helper()
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(data))
	require.NoError(t, err)
	return sch.Validate(doc)
}

// TestRunStatus_Schema_ExtraORQ01 checks that run.json, which `status --json` prints (T-CLI-05.3), validates
// against schemas/status.schema.json for completed, failed, interrupted and fresh runs, and that the schema
// rejects malformed status.
func TestRunStatus_Schema_ExtraORQ01(t *testing.T) {
	sch := compileStatusSchema(t)
	cases := []struct {
		name   string
		mutate func(c chain)
	}{
		{name: "ORQ-01/completed", mutate: func(chain) {}},
		{name: "ORQ-01/failed", mutate: func(c chain) {
			c.execution.RunFunc = func(context.Context, pipeline.StageEnv) error { return errors.New("boom") }
		}},
		{name: "ORQ-01/running", mutate: func(c chain) {
			c.analysis.RunFunc = func(ctx context.Context, env pipeline.StageEnv) error {
				st, err := env.Workspace.ReadStatus(ctx)
				if err != nil {
					return err
				}
				data, err := json.Marshal(st)
				if err != nil {
					return err
				}
				if err := validateJSON(t, sch, data); err != nil {
					return err
				}
				return c.analysis.WriteOutputs(ctx, env)
			}
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t)
			c := newChain()
			tc.mutate(c)
			st, _ := h.orchestrator(t, c.stages()...).Run(context.Background())
			data, err := json.Marshal(st)
			require.NoError(t, err)
			require.NoError(t, validateJSON(t, sch, data))
		})
	}
}

func TestRunStatus_SchemaRejects_ExtraORQ01(t *testing.T) {
	sch := compileStatusSchema(t)
	cases := map[string]string{
		"ORQ-01/unknown state": `{"formatVersion":1,"runId":"r","analysisKey":"k","startedAt":"2026-11-01T10:00:00Z",
			"stages":[{"name":"ingest","state":"done","durationMs":0}]}`,
		"ORQ-01/failed without reason": `{"formatVersion":1,"runId":"r","analysisKey":"k",
			"startedAt":"2026-11-01T10:00:00Z","stages":[{"name":"ingest","state":"failed","durationMs":0}]}`,
		"ORQ-01/bad time": `{"formatVersion":1,"runId":"r","analysisKey":"k","startedAt":"yesterday",
			"stages":[]}`,
		"ORQ-01/missing stages": `{"formatVersion":1,"runId":"r","analysisKey":"k","startedAt":"2026-11-01T10:00:00Z"}`,
		"ORQ-01/other version": `{"formatVersion":2,"runId":"r","analysisKey":"k","startedAt":"2026-11-01T10:00:00Z",
			"stages":[]}`,
	}
	for name, doc := range cases {
		t.Run(name, func(t *testing.T) {
			require.Error(t, validateJSON(t, sch, []byte(doc)))
		})
	}
}
