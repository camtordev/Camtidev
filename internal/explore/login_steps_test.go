package explore_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/explore/exploretest"
)

// stepsSite is an application that answers a login at the address of the login itself: its next step, without the
// password, or the system when the login was good.
type stepsSite struct {
	*exploretest.Site
	good bool
}

func (s stepsSite) Open(ctx context.Context) (explore.Tab, error) {
	tab, err := s.Site.Open(ctx)
	return &stepsTab{Tab: tab, site: s}, err
}

type stepsTab struct {
	explore.Tab
	site stepsSite
	in   bool
}

func (t *stepsTab) answer() explore.Page {
	return explore.Page{URL: t.site.Base + t.site.LoginPath, Status: 200, Title: "Next", Fingerprint: "fp:next"}
}

func (t *stepsTab) Submit(context.Context, []explore.Fill, string) (explore.Page, error) {
	t.in = t.site.good
	return t.answer(), nil
}

func (t *stepsTab) Visit(ctx context.Context, url string) (explore.Page, error) {
	if t.in {
		return t.answer(), nil
	}
	return t.Tab.Visit(ctx, url)
}

// CA-EXP-01.1: a login that stays at its address without a password in sight is good only when that address no longer
// asks for it: a login in two steps hides it to say that the user does not exist (Health-Care).
func TestEXP01_1_LoginThatStaysAtItsAddress(t *testing.T) {
	for _, good := range []bool{true, false} {
		logins, err := explore.New(explore.Deps{Browser: stepsSite{Site: exploretest.DemoSite(), good: good}}).
			SignIn(context.Background(), adminInput())

		require.NoError(t, err)
		assert.Equal(t, good, logins[0].OK, logins[0].Error)
	}
}

// memoryTab keeps the session only in the page: its scripts send it in a header, and opening the address again loses
// it.
type memoryTab struct {
	*stepsTab
	status int
}

type memorySite struct {
	stepsSite
	status int
}

func (s memorySite) Open(ctx context.Context) (explore.Tab, error) {
	tab, err := s.Site.Open(ctx)
	return &memoryTab{stepsTab: &stepsTab{Tab: tab, site: s.stepsSite}, status: s.status}, err
}

func (t *memoryTab) Submit(context.Context, []explore.Fill, string) (explore.Page, error) {
	page := t.answer()
	page.Requests = []explore.Request{{Method: "GET", URL: t.site.Base + "/api/customers", Type: "Fetch",
		Status: t.status, SendsSession: true}}
	return page, nil
}

// CA-EXP-01.1: a login that stays at its address is good when the scripts of the page already use its session: opening
// the address again would lose one that only the page keeps. A session that the server refuses proves nothing.
func TestEXP01_1_LoginKeptInTheMemoryOfThePage(t *testing.T) {
	for status, good := range map[int]bool{200: true, 401: false} {
		site := memorySite{stepsSite: stepsSite{Site: exploretest.DemoSite()}, status: status}
		logins, err := explore.New(explore.Deps{Browser: site}).SignIn(context.Background(), adminInput())

		require.NoError(t, err)
		assert.Equal(t, good, logins[0].OK, logins[0].Error)
	}
}
