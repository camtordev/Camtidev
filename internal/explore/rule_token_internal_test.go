package explore

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/camtordev/bunji/internal/model"
)

// CA-EXP-03.3: the address of another user proves that it cannot be repeated only when the message is about it: a reset
// form that refuses its own token says nothing of the address (super-blog).
func TestEXP03_3_MessageAboutSomethingElse(t *testing.T) {
	tested := ruleProbe{kind: model.RuleUnique}
	kinds := func(text string) []model.RuleKind {
		var out []model.RuleKind
		for _, p := range provenRules(text, tested, true) {
			out = append(out, p.kind)
		}
		return out
	}

	assert.Empty(t, kinds("This password reset token is invalid."))
	assert.Empty(t, kinds("El enlace ha caducado"))
	assert.Equal(t, []model.RuleKind{model.RuleExists}, kinds("We can't find a user with that e-mail address."))
	assert.Equal(t, []model.RuleKind{model.RuleUnique}, kinds("The email has already been taken."))
	assert.Equal(t, []model.RuleKind{model.RuleUnique}, kinds("Cette adresse est prise"), "in any other language")
}
