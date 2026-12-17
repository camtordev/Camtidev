package explore_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/explore/exploretest"
)

// TestEXP08_1_MaxStatesStopsAtTheLimit (T-EXP-08.1, U part): with a maximum of 5 states the run
// stops at 5 and reports coverage and the visits left per role.
func TestEXP08_1_MaxStatesStopsAtTheLimit(t *testing.T) {
	in := demoInput()
	in.Limits.MaxStates = 5
	res := explored(t, exploretest.DemoSite(), in)
	assert.Equal(t, explore.StopMaxStates, res.Report.Stopped)
	assert.Equal(t, 5, res.Report.States)
	assert.Len(t, res.Model.Entities.States, 5)
	assert.NotEmpty(t, res.Report.Coverage)
	require.NotEmpty(t, res.Report.PendingVisits)
	for _, v := range res.Report.PendingVisits {
		assert.NotEmpty(t, v.Role)
		assert.NotEmpty(t, v.Route)
	}
}

// TestEXP08_1_PendingFileWritten: Write saves explore/pending.json with the reason, the visits and
// the clicks left; without a limit the lists are empty.
func TestEXP08_1_PendingFileWritten(t *testing.T) {
	in := adminInput()
	in.Limits.MaxStates = 3
	res, err := explore.New(explore.Deps{Browser: statesSite()}).Explore(context.Background(), in)
	require.NoError(t, err)
	dir := t.TempDir()
	require.NoError(t, explore.Write(context.Background(), dir, res))
	var got explore.PendingList
	readJSON(t, filepath.Join(dir, explore.PendingFile), &got)
	assert.Equal(t, explore.StopMaxStates, got.Stopped)
	assert.Equal(t, res.Report.Frontier, got.Clicks)
	assert.NotEmpty(t, got.Clicks)

	empty := t.TempDir()
	require.NoError(t, explore.Write(context.Background(), empty, explored(t, exploretest.DemoSite(), demoInput())))
	data, err := os.ReadFile(filepath.Join(empty, explore.PendingFile))
	require.NoError(t, err)
	assert.JSONEq(t, `{"visits": [], "clicks": [], "forms": []}`, string(data))
}

// TestEXP08_1_TimeLimitWritesPending: the time limit, on the injected clock, leaves pending visits.
func TestEXP08_1_TimeLimitWritesPending(t *testing.T) {
	in := demoInput()
	in.Limits.Timeout = 4 * time.Second
	clock := &stepClock{now: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), step: time.Second}
	res, err := explore.New(explore.Deps{Browser: exploretest.DemoSite(), Clock: clock}).
		Explore(context.Background(), in)
	require.NoError(t, err)
	assert.Equal(t, explore.StopTimeout, res.Report.Stopped)
	assert.NotEmpty(t, res.Report.PendingList().Visits)
}

// loopSite has two public pages that link each other.
func loopSite() *exploretest.Site {
	pg := func(title, href string) explore.Page {
		return explore.Page{Title: title, Fingerprint: "fp:" + title, Text: []string{title},
			Elements: []explore.Element{exploretest.Link("Ir", href)}}
	}
	return &exploretest.Site{Base: "http://loop.test", LoginPath: "/a", Landing: "/a",
		Pages: map[string]exploretest.SitePage{
			"/a": {Public: true, Page: pg("A", "/b")}, "/b": {Public: true, Page: pg("B", "/a")},
		}}
}

// TestEXP08_2_MutualLinksEnd (T-EXP-08.2, U part): two pages that link each other are visited once
// each and the run ends without a limit.
func TestEXP08_2_MutualLinksEnd(t *testing.T) {
	site := loopSite()
	in := explore.Input{BaseURL: "http://loop.test"}
	res := explored(t, site, in)
	assert.Empty(t, res.Report.Stopped)
	assert.Len(t, res.Model.Entities.States, 2)
	assert.Equal(t, 1, site.Visits("/b"))
	assert.LessOrEqual(t, site.Visits("/a"), 2, "the start page and, at most, one direct visit")
}
