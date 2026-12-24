package model_test

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/model"
)

// CA-MOD-03.2: two custom rules of a field, or two guards of a route, are both true: neither replaces the other nor is
// a discrepancy, and a value with a comma stays whole.
func TestCustomRulesAndGuardsAreNotContradictions(t *testing.T) {
	screen := model.ScreenID("/upload", "GET")
	field := model.FieldID(screen, "photo")
	claim := func(subject, predicate, value string) model.Claim {
		return model.Claim{Subject: subject, Predicate: predicate, Value: value, Origin: model.OriginStatic,
			Evidence: []model.Evidence{{Kind: model.EvidenceCode, Ref: "a.php:1",
				Hash: "sha256:" + strings.Repeat("a", 64)}}}
	}
	b, err := model.NewBuilder()
	require.NoError(t, err)

	m, err := b.Build(context.Background(), model.Input{AnalysisKey: "k", Entities: model.Model{
		Screens: []model.Screen{{ID: screen, Route: "/upload", Method: "GET", TechStatus: model.TechOK,
			Visibility: model.VisibilityVisible}},
		Fields: []model.Field{{ID: field, Screen: screen, Name: "photo"}}},
		Claims: []model.Claim{claim(field, "rule:custom", "accept:jpg,png"),
			claim(field, "rule:custom", "maxSize:2048"),
			claim(screen, "route.middleware", "auth"), claim(screen, "route.middleware", "role:admin")}})

	require.NoError(t, err)
	var params [][]string
	for _, r := range m.Rules {
		params = append(params, r.Params)
	}
	assert.ElementsMatch(t, [][]string{{"accept:jpg,png"}, {"maxSize:2048"}}, params)
	assert.Empty(t, m.Discrepancies)
}
