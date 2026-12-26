package explore_test

import (
	"context"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/explore/exploretest"
)

// leavingSite has a button without a name, as an icon, that ends the session of the tab.
type leavingSite struct{ *exploretest.Site }

func (s leavingSite) Open(ctx context.Context) (explore.Tab, error) {
	tab, err := s.Site.Open(ctx)
	return &leavingTab{Tab: tab, site: s.Site}, err
}

type leavingTab struct {
	explore.Tab
	site *exploretest.Site
	gone bool
}

func (t *leavingTab) Visit(ctx context.Context, url string) (explore.Page, error) {
	if t.gone {
		url = t.site.Base + t.site.LoginPath
	}
	return t.Tab.Visit(ctx, url)
}

func (t *leavingTab) Submit(ctx context.Context, fills []explore.Fill, submit string) (explore.Page, error) {
	t.gone = false
	return t.Tab.Submit(ctx, fills, submit)
}

func (t *leavingTab) Click(ctx context.Context, selector string) (explore.Page, error) {
	if selector != "#leave" {
		return t.Tab.Click(ctx, selector)
	}
	page, err := t.Tab.Click(ctx, selector)
	t.gone = true
	page.Requests = append(page.Requests, explore.Request{Method: "POST", URL: t.site.Base + "/logout", Status: 302})
	return page, err
}

// CA-EXP-01.2: a button that ends the session without saying so does not turn the rest of the pages into denied ones.
func TestEXP01_2_SessionEndedByAnIcon(t *testing.T) {
	site := exploretest.DemoSite()
	panel := site.Pages["/panel"]
	panel.Page.Elements = append([]explore.Element{{Role: "button", Tag: "button", Type: "button", Selector: "#leave"}},
		panel.Page.Elements...)
	site.Pages["/panel"] = panel

	res, err := explore.New(explore.Deps{Browser: leavingSite{site}}).Explore(context.Background(), adminInput())

	require.NoError(t, err)
	assert.Equal(t, explore.AccessAllowed, route(t, res.Report, "/clientes").Access["admin"])
	leaves := 0
	for _, c := range site.Clicks() {
		if c == "/panel #leave" {
			leaves++
		}
	}
	assert.Equal(t, 1, leaves)
}

// panelTab lost its session after the first login. Only the panel shows it, and it sends to a login of its own: the
// other pages are public and look as they always do.
type panelTab struct {
	explore.Tab
	site   *exploretest.Site
	logins int
}

func (t *panelTab) Visit(ctx context.Context, url string) (explore.Page, error) {
	if t.logins == 1 && url == t.site.Base+"/admin/usuarios" {
		url = t.site.Base + "/admin/login"
	}
	return t.Tab.Visit(ctx, url)
}

func (t *panelTab) Submit(ctx context.Context, fills []explore.Fill, submit string) (explore.Page, error) {
	t.logins++
	return t.Tab.Submit(ctx, fills, submit)
}

type panelSite struct{ *exploretest.Site }

func (s panelSite) Open(ctx context.Context) (explore.Tab, error) {
	tab, err := s.Site.Open(ctx)
	return &panelTab{Tab: tab, site: s.Site}, err
}

// CA-EXP-01.2: a page that sends to another login than the known one also says that the session may have ended
// (Django_Ecommerce_Applictaion_Unify_Store, whose administrator was refused in its own panel).
func TestEXP01_2_SessionEndedBeforeThePanel(t *testing.T) {
	site := exploretest.DemoSite()
	own := site.Pages[site.LoginPath]
	own.Page.Fingerprint = "fp:panel-login"
	site.Pages["/admin/login"] = own

	res, err := explore.New(explore.Deps{Browser: panelSite{site}}).Explore(context.Background(), adminInput())

	require.NoError(t, err)
	assert.Equal(t, explore.AccessAllowed, route(t, res.Report, "/admin/usuarios").Access["admin"])
}

// The panel that no page links to is opened by itself first, and that visit says that the session ended too
// (Django_Ecommerce_Applictaion_Unify_Store, after the data was put back).
func TestEXP01_2_SessionEndedBeforeAPanelWithoutLinks(t *testing.T) {
	site := exploretest.DemoSite()
	own := site.Pages[site.LoginPath]
	own.Page.Fingerprint = "fp:panel-login"
	site.Pages["/admin/login"] = own
	for path, p := range site.Pages {
		p.Page.Elements = slices.DeleteFunc(slices.Clone(p.Page.Elements), func(e explore.Element) bool {
			return e.Href == "/admin/usuarios"
		})
		site.Pages[path] = p
	}
	in := adminInput()
	in.Routes = append(in.Routes, "/admin/usuarios")

	res, err := explore.New(explore.Deps{Browser: panelSite{site}}).Explore(context.Background(), in)

	require.NoError(t, err)
	assert.Equal(t, explore.AccessAllowed, route(t, res.Report, "/admin/usuarios").Access["admin"])
}
