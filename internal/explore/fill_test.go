package explore_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/explore/exploretest"
	"github.com/camtordev/bunji/internal/llm"
)

// schemaLLM keeps the names that each request requires.
type schemaLLM struct {
	required [][]string
}

func (s *schemaLLM) Complete(_ context.Context, req llm.Request) (llm.Response, error) {
	var schema struct {
		Required []string `json:"required"`
	}
	if err := json.Unmarshal(req.Schema, &schema); err != nil {
		return llm.Response{}, err
	}
	s.required = append(s.required, schema.Required)
	return llm.Response{JSON: []byte(`{}`)}, nil
}

// CA-EXP-07.1: a form that repeats the name of a field in each row asks the model for it once; a schema that requires
// a name twice is invalid and no such form was ever filled (inventory-management-system).
func TestEXP07_1_RepeatedFieldsAreAskedOnce(t *testing.T) {
	site := formSite()
	sp := site.Pages["/clientes/nuevo"]
	sp.Page.Elements = append(sp.Page.Elements,
		exploretest.Input("Cantidad", "items[]", "number", "form.customer", false),
		exploretest.Input("Cantidad", "items[]", "number", "form.customer", false))
	site.Pages["/clientes/nuevo"] = sp
	model := &schemaLLM{}

	_, err := explore.New(explore.Deps{Browser: site, LLM: model}).Explore(context.Background(), adminInput())

	require.NoError(t, err)
	found := false
	for _, names := range model.required {
		seen := map[string]bool{}
		for _, n := range names {
			assert.False(t, seen[n], n)
			seen[n] = true
		}
		found = found || seen["items[]"]
	}
	assert.True(t, found)
}
