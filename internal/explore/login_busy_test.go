package explore_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/explore/exploretest"
)

// busySite answers the first logins with a server error.
type busySite struct {
	*exploretest.Site
	failures *int
}

func (s busySite) Open(ctx context.Context) (explore.Tab, error) {
	tab, err := s.Site.Open(ctx)
	return busyTab{Tab: tab, site: s}, err
}

type busyTab struct {
	explore.Tab
	site busySite
}

func (t busyTab) Submit(ctx context.Context, fills []explore.Fill, submit string) (explore.Page, error) {
	if *t.site.failures == 0 {
		return t.Tab.Submit(ctx, fills, submit)
	}
	*t.site.failures--
	return explore.Page{URL: t.site.Base + t.site.LoginPath, Status: 500}, nil
}

// CA-EXP-01.1: a server that breaks down with the credentials did not refuse them, so they are sent once more
// (SafeZone). One that keeps failing is reported as it is.
func TestEXP01_1_LoginAgainWhenTheServerFails(t *testing.T) {
	for failures, enters := range map[int]bool{1: true, 9: false} {
		left := failures
		res, err := explore.New(explore.Deps{Browser: busySite{exploretest.DemoSite(), &left}}).
			Explore(context.Background(), adminInput())

		require.NoError(t, err)
		login := res.Report.Logins[0]
		assert.Equal(t, enters, login.OK)
		if !enters {
			assert.Contains(t, login.Error, "HTTP 500")
			assert.Equal(t, 7, left, "it is sent twice, not until it works")
		}
	}
}
