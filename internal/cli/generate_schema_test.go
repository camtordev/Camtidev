package cli_test

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/cli"
	"github.com/camtordev/bunji/internal/cli/clitest"
	"github.com/camtordev/bunji/internal/ingest"
	"github.com/camtordev/bunji/internal/model"
	"github.com/camtordev/bunji/internal/regen"
)

// TestCLI05_3_GenerateJSONMatchesItsSchema: every shape of generate --json is valid against the published schema
// (CA-CLI-05.3).
func TestCLI05_3_GenerateJSONMatchesItsSchema(t *testing.T) {
	root := projectWithConfig(t, validConfig)
	ok := cli.GenerateResult{Workspace: "/ws", Identity: ingest.Identity{Key: "k1", SHA: "abc", Reproducible: true}}
	withChanges := ok
	withChanges.Changes = &regen.Changes{FormatVersion: 1, Previous: "k0", Items: []regen.ModelChange{
		{Kind: model.ChangeAdded, Collection: "screens", ID: "scr_1", Label: "/customers"}}}
	tests := map[string]*clitest.GeneratorStub{
		"ok":            {Result: ok},
		"ok, changes":   {Result: withChanges},
		"needs_answer":  {Err: questionErr(), Result: cli.GenerateResult{Workspace: "/ws"}},
		"failed":        {Err: errors.New("boom"), Result: cli.GenerateResult{Workspace: "/ws"}},
		"failed no run": {Err: errors.New("config"), Result: cli.GenerateResult{}},
	}
	for name, stub := range tests {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t)
			h.deps.Generator = stub
			h.run("generate", "--path", root, "--json")
			validateAgainstSchema(t, "generate.schema.json", h.stdout.Bytes())
		})
	}
}

func TestGenerateSchemaIsNotVacuous(t *testing.T) {
	for name, doc := range map[string]string{
		"unknown status":      `{"status":"maybe","reproducible":true}`,
		"ok without key":      `{"status":"ok","reproducible":true}`,
		"needs_answer no q":   `{"status":"needs_answer","reproducible":false,"error":"x"}`,
		"unexpected property": `{"status":"failed","reproducible":false,"error":"x","extra":1}`,
		"bad change kind": `{"status":"ok","reproducible":true,"key":"k","workspace":"w",` +
			`"changes":{"formatVersion":1,"items":[{"kind":"moved","collection":"c","id":"i","label":"l"}]}}`,
	} {
		t.Run(name, func(t *testing.T) {
			require.Error(t, schemaError(t, "generate.schema.json", []byte(doc)))
		})
	}
	valid := `{"status":"ok","reproducible":true,"key":"k","workspace":"w"}`
	assert.NoError(t, schemaError(t, "generate.schema.json", []byte(valid)))
}
