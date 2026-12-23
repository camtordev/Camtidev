package brain

import (
	"bytes"
	"encoding/json"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// pageData extracts and decodes the JSON the page carries.
func pageData(t *testing.T, page []byte) view {
	t.Helper()
	m := regexp.MustCompile(`(?s)<script id="data" type="application/json">(.*?)</script>`).FindSubmatch(page)
	require.NotNil(t, m)
	var v view
	require.NoError(t, json.Unmarshal(m[1], &v))
	return v
}

func TestBrainHTML_CarriesEveryScreenWithItsSheet(t *testing.T) {
	page, err := HTML(Build(crmInput()), "es")
	require.NoError(t, err)
	v := pageData(t, page)
	assert.Equal(t, "abc123", v.Project.Commit)
	assert.Equal(t, []string{"admin", "staff"}, v.Roles)
	var list *screenView
	for i := range v.Screens {
		if v.Screens[i].Route == "/clientes" {
			list = &v.Screens[i]
		}
	}
	require.NotNil(t, list)
	assert.ElementsMatch(t, []string{"auth", "loadUser"}, list.Guards)
	assert.Equal(t, map[string]string{"admin": "allowed", "staff": "allowed"}, list.Access)
	assert.Equal(t, []string{"cdn.jsdelivr.net"}, list.External)
	require.Len(t, list.Fields, 1)
	assert.Equal(t, []string{"email", "required"}, list.Fields[0].Rules)
	assert.Equal(t, "El correo es obligatorio.", list.Fields[0].Messages["required"]["es"])
	require.Len(t, list.Links, 1)
	assert.Equal(t, "/clientes/:id", list.Links[0].To)
	assert.Contains(t, string(page), "<title>Cerebro de crm</title>")
}

// The page is written for a hostile application: its texts travel as JSON with <, > and & escaped, the page writes
// them with textContent, and the shell has no markup from the application.
func TestBrainHTML_ApplicationTextNeverBecomesMarkup(t *testing.T) {
	in := crmInput()
	in.Project.Name = `<b>crm</b>`
	in.Model.Screens[0].Title = `<img src=x onerror=alert(1)>`
	in.Untrusted = append(in.Untrusted, Untrusted{Route: "/login", Text: `</script><script>alert(1)</script>`})
	page, err := HTML(Build(in), "es")
	require.NoError(t, err)
	s := string(page)
	assert.NotContains(t, s, "<img src=x")
	assert.NotContains(t, s, "</script><script>alert")
	assert.NotContains(t, s, "<b>crm</b>")
	assert.Contains(t, s, "&lt;b&gt;crm&lt;/b&gt;", "the title is escaped")
	assert.Equal(t, 2, strings.Count(s, "</script>"), "only the two scripts of the page close")
	assert.NotContains(t, s, "innerHTML")
	var login screenView
	for _, sc := range pageData(t, page).Screens {
		if sc.Route == "/login" {
			login = sc
		}
	}
	assert.Contains(t, login.Untrusted, `</script><script>alert(1)</script>`, "kept as data")
}

// The page loads nothing from the network: no external script, style or image, and a policy that forbids them.
func TestBrainHTML_SelfContained(t *testing.T) {
	assert.NotRegexp(t, `(?i)(src|href)\s*=\s*["']?https?:`, pageTemplate)
	assert.NotContains(t, pageTemplate, "http://")
	assert.NotContains(t, pageTemplate, "https://")
	assert.Contains(t, pageTemplate, `content="default-src 'none'`)
}

func TestBrainHTML_SameGraphSameBytesAndLanguages(t *testing.T) {
	a, err := HTML(Build(crmInput()), "es")
	require.NoError(t, err)
	b, err := HTML(Build(crmInput()), "es")
	require.NoError(t, err)
	assert.True(t, bytes.Equal(a, b))
	en, err := HTML(Build(crmInput()), "en")
	require.NoError(t, err)
	assert.Equal(t, "Search a screen, field or button", pageData(t, en).T["search"])
	fr, err := HTML(Build(crmInput()), "fr")
	require.NoError(t, err)
	assert.Equal(t, "en", map[bool]string{true: "en"}[pageData(t, fr).T["search"] == pageTexts["en"]["search"]],
		"an unknown language falls back to English")
}
