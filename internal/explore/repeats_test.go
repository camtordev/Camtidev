package explore_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/explore/exploretest"
)

// orderSite writes down the clicks and the forms sent, in order.
type orderSite struct {
	*exploretest.Site
	did []string
}

func (s *orderSite) Open(ctx context.Context) (explore.Tab, error) {
	tab, err := s.Site.Open(ctx)
	return &orderTab{Tab: tab, site: s}, err
}

type orderTab struct {
	explore.Tab
	site *orderSite
	at   string
}

func (t *orderTab) Visit(ctx context.Context, url string) (explore.Page, error) {
	t.at = strings.TrimPrefix(url, t.site.Base)
	return t.Tab.Visit(ctx, url)
}

func (t *orderTab) Click(ctx context.Context, selector string) (explore.Page, error) {
	t.site.did = append(t.site.did, "click "+t.at+" "+selector)
	return t.Tab.Click(ctx, selector)
}

func (t *orderTab) Probe(ctx context.Context, fills []explore.Fill, submit string) (explore.Page, error) {
	t.site.did = append(t.site.did, "form")
	return t.Tab.Probe(ctx, fills, submit)
}

// HU-EXP-02, HU-EXP-08: the control that every page has, and does the same on all of them, is clicked on the first
// ones; the rest of its clicks wait until the forms have been sent, and none is lost.
func TestEXP02_RepeatedControlsAfterTheForms(t *testing.T) {
	site := &orderSite{Site: &exploretest.Site{Base: "http://demo.test", LoginPath: "/login", Landing: "/p1",
		Home: "/p1", Pages: map[string]exploretest.SitePage{}}}
	in := explore.Input{AnalysisKey: "demo", BaseURL: site.Base}
	for i := range 6 {
		path := fmt.Sprintf("/p%d", i+1)
		in.Routes = append(in.Routes, path)
		page := explore.Page{Title: path, Fingerprint: "fp:" + path, Elements: []explore.Element{
			button("Tema", "#theme", ""), button("Detalle "+string(rune('A'+i)), "#own", "")}}
		if i == 0 {
			page.Elements = append(page.Elements, exploretest.Input("Nombre", "name", "text", "#f", true),
				exploretest.Button("Guardar", "#f"))
		}
		open := func(name string) exploretest.Click {
			after := page
			after.Fingerprint += "+" + name
			after.Elements = append(slices.Clone(page.Elements), button(name, "#new", ""))
			return exploretest.Click{Page: after}
		}
		site.Pages[path] = exploretest.SitePage{Public: true, Page: page,
			Clicks: map[string]exploretest.Click{"#theme": open("Oscuro"), "#own": open("Cerrar " + path)}}
	}

	_, err := explore.New(explore.Deps{Browser: site}).Explore(context.Background(), in)

	require.NoError(t, err)
	form := slices.Index(site.did, "form")
	require.Positive(t, form)
	count := func(did []string, end string) int {
		return len(slices.DeleteFunc(slices.Clone(did), func(d string) bool { return !strings.HasSuffix(d, end) }))
	}
	assert.Equal(t, 2, count(site.did[:form], "#theme"), "two pages say that it does the same")
	assert.Equal(t, 6, count(site.did, "#theme"), "the others are clicked at the end")
	assert.Equal(t, 6, count(site.did[:form], "#own"), "a control of one page does not wait")
}
