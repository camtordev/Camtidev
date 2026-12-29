package explore_test

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/explore/exploretest"
)

// twoDoors is a system whose staff has a login of its own: the one of the customers refuses it.
type twoDoors struct{ *exploretest.Site }

func (s twoDoors) Open(ctx context.Context) (explore.Tab, error) {
	tab, err := s.Site.Open(ctx)
	return &doorTab{Tab: tab}, err
}

type doorTab struct {
	explore.Tab
	at string
}

func (t *doorTab) Visit(ctx context.Context, url string) (explore.Page, error) {
	t.at = url
	return t.Tab.Visit(ctx, url)
}

func (t *doorTab) Submit(ctx context.Context, fills []explore.Fill, submit string) (explore.Page, error) {
	if !strings.HasSuffix(t.at, "/staff/login") && !strings.HasSuffix(t.at, "/admin") {
		fills = append([]explore.Fill{}, fills...)
		fills[0].Value = "nobody"
	}
	return t.Tab.Submit(ctx, fills, submit)
}

// CA-EXP-01.1: a user that the first login refuses is tried in the other logins of the code before it is given up, and
// what it sees is explored; one that nobody takes is reported once, at the first (Fleure-Flower).
func TestEXP01_1_LoginOfTheStaff(t *testing.T) {
	run := func(password string) *explore.Result {
		site := exploretest.DemoSite()
		staff := site.Pages[site.LoginPath]
		staff.Page.Fingerprint, staff.Public = "fp:staff", true
		site.Pages["/staff/login"] = staff
		in := adminInput()
		in.Roles[0].Password += password
		in.Routes = append(in.Routes, "/staff/login")
		res, err := explore.New(explore.Deps{Browser: twoDoors{site}}).Explore(context.Background(), in)
		require.NoError(t, err)
		require.Len(t, res.Report.Logins, 1)
		return res
	}

	res := run("")
	assert.True(t, res.Report.Logins[0].OK, res.Report.Logins[0].Error)
	assert.Equal(t, "/staff/login", res.Report.Logins[0].Page)
	assert.Equal(t, explore.AccessAllowed, route(t, res.Report, "/clientes").Access["admin"])

	res = run("wrong")
	assert.False(t, res.Report.Logins[0].OK)
	assert.Equal(t, "/login", res.Report.Logins[0].Page)
}

// CA-EXP-01.1: the entry of a panel may be the login of its staff, whatever its address says, and is tried too; the
// logins that refused a user are reported (Jail-Vms).
func TestEXP01_1_PanelThatIsALogin(t *testing.T) {
	run := func(password string) explore.Login {
		site := exploretest.DemoSite()
		staff := site.Pages[site.LoginPath]
		staff.Page.Fingerprint, staff.Public = "fp:staff", true
		site.Pages["/admin"] = staff
		in := adminInput()
		in.Roles[0].Password += password
		in.Routes = append(in.Routes, "/admin")
		res, err := explore.New(explore.Deps{Browser: twoDoors{site}}).Explore(context.Background(), in)
		require.NoError(t, err)
		require.Len(t, res.Report.Logins, 1)
		return res.Report.Logins[0]
	}

	in := run("")
	assert.True(t, in.OK, in.Error)
	assert.Equal(t, "/admin", in.Page)
	assert.Empty(t, in.Refused)
	assert.Equal(t, []string{"/login", "/admin"}, run("wrong").Refused)
}
