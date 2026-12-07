package openapi_test

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/analysis"
	"github.com/camtordev/bunji/internal/analysis/openapi"
	"github.com/camtordev/bunji/internal/model"
)

const sample = `openapi: 3.0.3
info: {title: demo, version: "1"}
paths:
  /clients:
    post:
      operationId: createClient
      requestBody:
        content:
          application/json:
            schema:
              $ref: "#/components/schemas/Client"
  /clients/{id}:
    parameters:
      - name: id
        in: path
        required: true
        schema: {type: integer, minimum: 1}
    get:
      responses: {}
components:
  schemas:
    Client:
      type: object
      required: [name]
      properties:
        name: {type: string, maxLength: 50}
        kind: {type: string, enum: [a, b]}
`

func write(t *testing.T, rel, content string) string {
	t.Helper()
	dir := t.TempDir()
	full := filepath.Join(dir, rel)
	require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o750))
	require.NoError(t, os.WriteFile(full, []byte(content), 0o600))
	return dir
}

func extract(t *testing.T, dir string) analysis.Extraction {
	t.Helper()
	got, err := openapi.New(nil).Extract(context.Background(), dir, analysis.StackReport{})
	require.NoError(t, err)
	return got
}

func find(facts []analysis.Fact, subject, predicate string) *analysis.Fact {
	for i := range facts {
		if facts[i].Subject == subject && facts[i].Predicate == predicate {
			return &facts[i]
		}
	}
	return nil
}

// T-ANA-03.1: a required field with maxLength 50 gives both constraints with origin openapi.
func TestANA03_1_RequiredAndMaxLengthImported(t *testing.T) {
	got := extract(t, write(t, "openapi.yaml", sample))
	subject := "field:POST /clients.name"
	req := find(got.Facts, subject, "required")
	max := find(got.Facts, subject, "rule:maxLength")
	require.NotNil(t, req)
	require.NotNil(t, max)
	assert.Equal(t, "50", max.Value)
	for _, f := range []*analysis.Fact{req, max} {
		assert.Equal(t, model.OriginOpenAPI, f.Origin)
		require.Len(t, f.Evidence, 1)
		assert.Equal(t, model.EvidenceOpenAPI, f.Evidence[0].Kind)
		assert.True(t, strings.HasPrefix(f.Evidence[0].Ref, "openapi.yaml:"))
		assert.NotEmpty(t, f.Evidence[0].Hash)
	}
	assert.Equal(t, "createClient", find(got.Facts, "route:POST /clients", "route").Value)
	assert.Equal(t, "a,b", find(got.Facts, "field:POST /clients.kind", "rule:enum").Value)
	assert.Equal(t, "1", find(got.Facts, "field:GET /clients/{id}.id", "rule:minimum").Value)
	assert.NotNil(t, find(got.Facts, "field:GET /clients/{id}.id", "required"))
	assert.Equal(t, analysis.SourceImported, got.Sources[0].Status)
}

// The evidence line points at the property in the document.
func TestANA03_EvidenceLine(t *testing.T) {
	got := extract(t, write(t, "docs/api/openapi.yaml", sample))
	f := find(got.Facts, "field:POST /clients.name", "rule:maxLength")
	require.NotNil(t, f)
	n, err := strconv.Atoi(strings.TrimPrefix(f.Evidence[0].Ref, "docs/api/openapi.yaml:"))
	require.NoError(t, err)
	assert.Contains(t, strings.Split(sample, "\n")[n-1], "name:")
}

// T-ANA-03.2: F-LAR has no OpenAPI: no error and the absence is reported.
func TestANA03_2_AbsenceIsReported(t *testing.T) {
	got := extract(t, filepath.Join("..", "..", "..", "testdata", "fixtures", "f-lar"))
	assert.Empty(t, got.Facts)
	require.Len(t, got.Sources, 1)
	assert.Equal(t, analysis.Source{Name: "openapi", Status: analysis.SourceAbsent}, got.Sources[0])
}

// T-ANA-03.3: a broken document is discarded with a warning and gives no facts.
func TestANA03_3_BrokenDocumentIsDiscarded(t *testing.T) {
	for name, content := range map[string]string{
		"syntax":     "openapi: 3.0.0\npaths: {\n  /a: [",
		"no-paths":   "openapi: 3.0.0\ninfo: {}\n",
		"no-version": "paths: {}\n",
	} {
		t.Run(name, func(t *testing.T) {
			got := extract(t, write(t, "openapi.json", content))
			assert.Empty(t, got.Facts)
			require.Len(t, got.Sources, 1)
			assert.Equal(t, analysis.SourceInvalid, got.Sources[0].Status)
			assert.NotEmpty(t, got.Sources[0].Detail)
		})
	}
}

func TestANA03_JSONAndSwagger2(t *testing.T) {
	doc := `{"swagger":"2.0","paths":{"/u":{"post":{"parameters":[{"in":"body","name":"b",
"schema":{"type":"object","required":["email"],"properties":{"email":{"type":"string","pattern":"^.+@.+$"}}}},
{"in":"query","name":"q","type":"string","required":true}]}}}}`
	got := extract(t, write(t, "swagger.json", doc))
	assert.NotNil(t, find(got.Facts, "field:POST /u.email", "required"))
	assert.Equal(t, "^.+@.+$", find(got.Facts, "field:POST /u.email", "rule:pattern").Value)
	assert.Equal(t, "string", find(got.Facts, "field:POST /u.q", "type").Value)
}
