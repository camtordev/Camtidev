package explore_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/camtordev/bunji/internal/model"
)

// TestEXP03_ServerLengthLimitIsProbed: a name without maxlength in the page, whose limit only the server checks, as
// in Laravel ("max:50") or WTForms (Length) forms, is probed with an overlong value, and the limit the server
// message names becomes the maxLength rule (HU-EXP-03). Before, the boundary submission left it out.
func TestEXP03_ServerLengthLimitIsProbed(t *testing.T) {
	site := formSite()
	form := site.Pages["/clientes/nuevo"]
	for i, e := range form.Page.Elements {
		if e.Field == "name" {
			form.Page.Elements[i].MaxLength = 0
		}
	}
	site.Pages["/clientes/nuevo"] = form

	m := built(t, explored(t, site, adminInput()))

	name := model.FieldID(model.ScreenID("/clientes/nuevo", "GET"), "name")
	r := ruleOf(t, m, name, model.RuleMaxLength)
	assert.Equal(t, []string{"80"}, r.Params, "the limit comes from the server message")
	assert.Equal(t, "El nombre no puede superar 80 caracteres.", r.Messages["es"])
	email := model.FieldID(model.ScreenID("/clientes/nuevo", "GET"), "correo")
	for _, other := range m.Rules {
		if other.Kind == model.RuleMaxLength {
			// The edit form has the same name field; the email, whose server names no limit, gets none.
			assert.Equal(t, []string{"80"}, other.Params, other.Field)
			assert.NotEqual(t, email, other.Field)
		}
	}
}
