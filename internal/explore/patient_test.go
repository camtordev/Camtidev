package explore_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/explore/exploretest"
	"github.com/camtordev/bunji/internal/model"
)

// turnstile is a site that attends some requests in each window, and the clock of the exploration.
type turnstile struct {
	*exploretest.Site
	now   time.Time
	room  int
	every time.Duration

	began   time.Time
	used    int
	refused map[string]int // by what was being done
}

func (s *turnstile) Now() time.Time { return s.now }

func (s *turnstile) wait(_ context.Context, d time.Duration) error {
	s.now = s.now.Add(d)
	return nil
}

// attends counts a request and reports whether it fits.
func (s *turnstile) attends(what string) bool {
	if s.now.Sub(s.began) >= s.every {
		s.began, s.used = s.now, 0
	}
	s.used++
	if s.used > s.room {
		s.refused[what]++
	}
	return s.used <= s.room
}

func (s *turnstile) Open(ctx context.Context) (explore.Tab, error) {
	tab, err := s.Site.Open(ctx)
	return turnstileTab{Tab: tab, site: s}, err
}

type turnstileTab struct {
	explore.Tab
	site *turnstile
}

func (t turnstileTab) answer(what, url string, do func() (explore.Page, error)) (explore.Page, error) {
	if !t.site.attends(what) {
		return explore.Page{URL: url, Status: 429, Fingerprint: "refused"}, nil
	}
	return do()
}

func (t turnstileTab) Visit(ctx context.Context, url string) (explore.Page, error) {
	return t.answer("visit", url, func() (explore.Page, error) { return t.Tab.Visit(ctx, url) })
}

func (t turnstileTab) Probe(ctx context.Context, f []explore.Fill, submit string) (explore.Page, error) {
	return t.answer("probe", "", func() (explore.Page, error) { return t.Tab.Probe(ctx, f, submit) })
}

func (t turnstileTab) Click(ctx context.Context, selector string) (explore.Page, error) {
	return t.answer("click", "", func() (explore.Page, error) { return t.Tab.Click(ctx, selector) })
}

func throughTurnstile(t *testing.T, room int, every time.Duration) (*explore.Result, *turnstile) {
	t.Helper()
	s := &turnstile{Site: exploretest.DemoSite(), now: time.Unix(1000, 0), room: room, every: every,
		refused: map[string]int{}}
	res, err := explore.New(explore.Deps{Browser: s, Clock: s, Pause: s.wait}).
		Explore(context.Background(), adminInput())
	require.NoError(t, err)
	return res, s
}

// CA-EXP-01.2, CA-EXP-02.1: an application that limits the requests shows the same pages, only later (mini-digi).
func TestEXP01_2_LimitOfRequestsIsWaitedFor(t *testing.T) {
	free, _ := throughTurnstile(t, 1<<30, time.Minute)
	res, s := throughTurnstile(t, 7, time.Minute)

	assert.Equal(t, free.Report.Routes, res.Report.Routes)
	assert.Equal(t, free.Report.States, res.Report.States)
	assert.Positive(t, s.refused["visit"], "the limit was met")
	assert.LessOrEqual(t, s.refused["click"]+s.refused["probe"], 2, "once it is known, it is not met half way")
}

// CA-EXP-01.2: a page that the application never attended is pending, and it is not said to be open to the role.
func TestEXP01_2_RefusedPageIsNotSeen(t *testing.T) {
	res, _ := throughTurnstile(t, 7, 1000*time.Hour)

	assert.NotEmpty(t, res.Report.PendingVisits)
	for _, v := range res.Report.PendingVisits {
		for _, r := range res.Report.Routes {
			if r.Route == v.Route {
				assert.NotContains(t, r.Access, v.Role, r.Route)
			}
		}
	}
}

// CA-REV-03.1: a notice in place of the pages is a doubt about the whole analysis.
func TestREV03_1_PagesThatShowTheSame(t *testing.T) {
	var m model.Model
	add := func(screen, fingerprint string) {
		m.States = append(m.States, model.State{Screen: screen, Fingerprint: fingerprint, Kind: model.StatePage})
	}
	for _, s := range []string{"a", "b", "c", "d", "e", "f"} {
		add(s, "notice")
	}
	add("g", "home")
	same, all := explore.PagesAlike(m)
	assert.Equal(t, [2]int{6, 7}, [2]int{same, all})

	for _, s := range []string{"h", "i", "j", "k", "l", "m"} {
		add(s, s)
	}
	same, _ = explore.PagesAlike(m)
	assert.Zero(t, same, "six empty lists of thirteen screens are normal")
}
