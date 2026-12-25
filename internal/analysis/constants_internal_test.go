package analysis

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/camtordev/bunji/internal/model"
)

// HU-ANA-03: the limit of a rule is the value of the constant that the annotation names, of its class or of another; an
// unknown one stays as the code writes it.
func TestANA03_LimitsInConstants(t *testing.T) {
	at := []model.Evidence{{Kind: model.EvidenceCode, Ref: "src/main/java/a/Form.java:9"}}
	facts := []Fact{{Predicate: "rule:maxLength", Value: "Limits.NAME_MAX"},
		{Predicate: "rule:min", Value: "OWN_MIN", Evidence: at}, {Predicate: "rule:max", Value: "a.b.Limits.NAME_MAX"},
		{Predicate: "rule:max", Value: "Other.X_Y"}, {Predicate: "field", Value: "OWN_MIN", Evidence: at}}

	withConstants(facts, map[string]string{"Limits.NAME_MAX": "12", "Form.OWN_MIN": "2"})

	var got []string
	for _, f := range facts {
		got = append(got, f.Value)
	}
	assert.Equal(t, []string{"12", "2", "12", "Other.X_Y", "OWN_MIN"}, got)
}
