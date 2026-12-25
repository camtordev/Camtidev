package explore_test

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/explore/exploretest"
	"github.com/camtordev/bunji/internal/model"
)

// CA-EXP-03.2: a password that is too short, and another one in its confirmation, make the server name both rules.
// Laravel writes the second one beside the password, but the user breaks it in the confirmation.
func TestEXP03_2_RulesOfAPasswordAndItsConfirmation(t *testing.T) {
	site := exploretest.DemoSite()
	button := exploretest.Button("Crear cuenta", "form.alta")
	first := exploretest.Input("Clave", "clave", "password", "form.alta", true)
	second := exploretest.Input("Repite la clave", "clave_confirmation", "password", "form.alta", true)
	validate := func(v map[string]string) map[string]string {
		switch a, b := v[first.Selector], v[second.Selector]; {
		case a == "":
			return map[string]string{first.Selector: "La clave es obligatoria."}
		case len(a) < 8:
			return map[string]string{first.Selector: "La clave debe tener al menos 8 caracteres."}
		case a != b:
			return map[string]string{first.Selector: "Las claves no coinciden."}
		}
		return nil
	}
	mismatch := func(v map[string]string) map[string]string {
		if v[first.Selector] != v[second.Selector] {
			return map[string]string{first.Selector: "Las claves no coinciden."}
		}
		return nil
	}
	for name, c := range map[string]struct {
		validate func(map[string]string) map[string]string
		want     [][3]string
	}{
		"too short": {validate, [][3]string{{"clave", "required", ""}, {"clave", "minLength", "8"}}},
		"different": {mismatch, [][3]string{{"clave_confirmation", "custom", "equalTo:clave"}}},
	} {
		t.Run(name, func(t *testing.T) {
			site.Pages["/registro"] = exploretest.SitePage{Public: true,
				Page: explore.Page{Title: "Alta", Fingerprint: "fp:alta", Lang: "es",
					Elements: []explore.Element{first, second, button}},
				Forms: map[string]exploretest.Form{button.Selector: {Validate: c.validate, Next: "/login"}}}
			in := adminInput()
			in.Routes = append(in.Routes, "/registro")

			res, err := explore.New(explore.Deps{Browser: guestSite{site}}).Explore(context.Background(), in)

			require.NoError(t, err)
			screen := model.ScreenID("/registro", "GET")
			var got [][3]string
			for _, field := range []string{"clave", "clave_confirmation"} {
				for _, cl := range res.Model.Claims {
					rule, ok := strings.CutPrefix(cl.Predicate, "rule:")
					if ok && cl.Subject == model.FieldID(screen, field) {
						got = append(got, [3]string{field, rule, cl.Value})
					}
				}
			}
			assert.Subset(t, got, c.want)
			assert.NotContains(t, got, [3]string{"clave", "custom", "equalTo:clave"})
		})
	}
}
