package analysis

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/camtordev/bunji/internal/model"
)

func limit(origin model.Origin, predicate, value, ref string) Fact {
	return Fact{Subject: "field:signup.password", Predicate: predicate, Value: value, Origin: origin,
		Evidence: []model.Evidence{{Kind: model.EvidenceCode, Ref: ref}}}
}

// CA-ANA-04.1: of two limits of one form only the one that implies the other is a rule (Health-Care). Two sources that
// disagree are a contradiction, which stays for the model (CA-MOD-03.1).
func TestANA04_1_StrictestLimitOfAForm(t *testing.T) {
	low, high := limit(model.OriginStatic, "rule:minLength", "1", "a.ts:1"),
		limit(model.OriginStatic, "rule:minLength", "8", "a.ts:2")
	wide, narrow := limit(model.OriginStatic, "rule:maxLength", "100", "a.ts:3"),
		limit(model.OriginStatic, "rule:maxLength", "40", "a.ts:4")
	other := limit(model.OriginStatic, "rule:minLength", "12", "b.ts:1")
	asked := limit(model.OriginIntrospection, "rule:maxLength", "20", "a.ts:4")

	assert.Equal(t, []Fact{high, narrow}, strictest([]Fact{low, high, wide, narrow}))
	assert.Equal(t, []Fact{high, other}, strictest([]Fact{high, other}))
	assert.Equal(t, []Fact{narrow, asked}, strictest([]Fact{narrow, asked}))
}

// CA-ANA-04.1: the field that repeats another one has the rule too, whatever name it has (planvio).
func TestANA04_1_RepeatedFieldOfAnyName(t *testing.T) {
	c := newCatalog([]Fact{limit(model.OriginStatic, "rule:custom", "same:again", "a.php:1"),
		{Subject: "field:signup.again", Predicate: "rule:required", Origin: model.OriginStatic}})

	last := c.forms["signup"].facts["again"][1]
	assert.Equal(t, "field:signup.again equalTo:password", last.Subject+" "+last.Value)
}
