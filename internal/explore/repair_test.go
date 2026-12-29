package explore_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/explore/exploretest"
)

// CA-EXP-03.1: the answers of the application lead to values that it takes: a shorter text for a limit that only the
// server knows, and another form of value for a field that says that its own is not valid, in any language.
func TestEXP03_1_ValuesFoundInTheAnswers(t *testing.T) {
	s := formSite()
	page := s.Pages["/clientes/nuevo"]
	form := page.Forms[saveSel]
	var name, other string
	for _, e := range page.Page.Elements {
		if e.Tag == "input" && e.Type != "email" && e.Selector != "" {
			name = e.Selector
		} else if e.Type == "email" {
			other = e.Selector
		}
	}
	require.NotEmpty(t, name)
	form.Validate = func(v map[string]string) map[string]string {
		switch {
		case v[name] == "":
			return map[string]string{name: "fehlt"}
		case len(v[name]) > 7:
			return map[string]string{name: "Höchstens 7 Zeichen"}
		case v[name] != "5" || v[other] == "":
			return map[string]string{name: "ungültig"}
		}
		return nil
	}
	page.Forms = map[string]exploretest.Form{saveSel: form}
	s.Pages["/clientes/nuevo"] = page

	res := explored(t, s, adminInput())

	got := probesOf(res.Report, "/clientes/nuevo")
	require.NotEmpty(t, got)
	last := got[len(got)-1]
	assert.Equal(t, "valid", last.Kind)
	assert.True(t, last.Accepted)
	assert.LessOrEqual(t, len(got), 8)
}
