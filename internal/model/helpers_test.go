package model_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/camtordev/camtidev/internal/model"
)

// tiny is a small model input: a customer form with an email field, built by ID functions.
type tiny struct {
	role, screen, state, element, field string
}

func newTiny() tiny {
	screen := model.ScreenID("/customers/create", "GET")
	state := model.StateID(screen, model.StatePage, "sha256:form")
	element := model.ElementID(state, "textbox", "Correo electrónico", 0)
	return tiny{
		role: model.RoleID("staff"), screen: screen, state: state, element: element,
		field: model.FieldID(screen, "email"),
	}
}

// entities returns the entities of the tiny model; extra screens are appended.
func (x tiny) entities(extra ...model.Screen) model.Model {
	return model.Model{
		Roles: []model.Role{{Name: "staff"}},
		Screens: append([]model.Screen{{
			Route: "/customers/create", Method: "GET", Title: "Nuevo cliente", Roles: []string{x.role},
			TechStatus: model.TechOK, Visibility: model.VisibilityVisible,
		}}, extra...),
		States: []model.State{{Screen: x.screen, Kind: model.StatePage, Fingerprint: "sha256:form"}},
		Elements: []model.Element{{
			State: x.state, Kind: "input", AccessibleRole: "textbox", AccessibleName: "Correo electrónico",
			Locators: []model.Locator{{Strategy: "label", Value: "Correo electrónico"}},
		}},
		Fields: []model.Field{{Screen: x.screen, Name: "email", Element: x.element}},
	}
}

func codeEvidence(ref string) model.Evidence {
	return model.Evidence{Kind: model.EvidenceCode, Ref: ref, Hash: "sha256:" + hex64("a")}
}

func shotEvidence(state string) model.Evidence {
	return model.Evidence{Kind: model.EvidenceScreenshot, Ref: state}
}

func hex64(c string) string {
	out := ""
	for range 64 {
		out += c
	}
	return out
}

// maxLengthClaims are the claims of T-MOD-03.1: static says 50, the sandbox observes 100.
func (x tiny) maxLengthClaims() []model.Claim {
	return []model.Claim{
		{Subject: x.field, Predicate: "rule:maxLength", Value: "50", Origin: model.OriginStatic,
			Evidence: []model.Evidence{codeEvidence("app/Http/Requests/StoreCustomerRequest.php:13")}},
		{Subject: x.field, Predicate: "rule:maxLength", Value: "100", Origin: model.OriginSandbox,
			Evidence: []model.Evidence{shotEvidence(x.state)}},
	}
}

func build(t *testing.T, in model.Input) *model.Model {
	t.Helper()
	b, err := model.NewBuilder()
	require.NoError(t, err)
	m, err := b.Build(t.Context(), in)
	require.NoError(t, err)
	return m
}

func factsOf(m *model.Model, subject, predicate string) []model.Fact {
	var out []model.Fact
	for _, f := range m.Facts {
		if f.Subject == subject && f.Predicate == predicate {
			out = append(out, f)
		}
	}
	return out
}
