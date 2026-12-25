package explore_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/explore/exploretest"
	"github.com/camtordev/bunji/internal/pipeline"
)

// fragileLauncher gives browsers that end for ever when they open a page.
type fragileLauncher struct {
	*exploretest.Launcher
	fatal    string
	launches int
}

func (l *fragileLauncher) Launch(ctx context.Context, t explore.Target) (explore.Session, error) {
	l.launches++
	s, err := l.Launcher.Launch(ctx, t)
	return &fragileSession{Session: s, fatal: l.fatal}, err
}

type fragileSession struct {
	explore.Session
	fatal string
	dead  bool
}

func (s *fragileSession) Open(ctx context.Context) (explore.Tab, error) {
	if s.dead {
		return nil, context.Canceled
	}
	tab, err := s.Session.Open(ctx)
	return fragileTab{Tab: tab, session: s}, err
}

type fragileTab struct {
	explore.Tab
	session *fragileSession
}

func (t fragileTab) Visit(ctx context.Context, url string) (explore.Page, error) {
	if t.session.dead = t.session.dead || strings.HasSuffix(url, t.session.fatal); t.session.dead {
		return explore.Page{}, context.Canceled
	}
	return t.Tab.Visit(ctx, url)
}

func (t fragileTab) Click(ctx context.Context, selector string) (explore.Page, error) {
	if t.session.dead {
		return explore.Page{}, context.Canceled
	}
	return t.Tab.Click(ctx, selector)
}

// HU-EXP-01: a page that ends the browser costs that page and nothing else: the exploration goes on in another browser,
// where the roles log in again, with what it knew (Django-eCommerce-Website).
func TestEXP01_PageThatEndsTheBrowser(t *testing.T) {
	explored := func(fatal string) (*fragileLauncher, map[string]explore.RouteReport) {
		l := &fragileLauncher{Launcher: &exploretest.Launcher{Site: exploretest.DemoSite()}, fatal: fatal}
		env := stageEnv(t)
		require.NoError(t, explore.NewStage(explore.StageOptions{Launcher: l, Resetter: &countingResetter{}}).
			Run(context.Background(), env))
		return l, reported(t, env)
	}
	_, whole := explored("/nowhere")
	l, routes := explored("/graficos")

	assert.Greater(t, l.launches, 1)
	assert.LessOrEqual(t, l.launches, 5)
	require.Len(t, routes, len(whole))
	for name, r := range whole {
		if name != "/graficos" {
			assert.Equal(t, r.Access, routes[name].Access, name)
		}
	}
}

// reported reads the routes of the report that a stage wrote.
func reported(t *testing.T, env pipeline.StageEnv) map[string]explore.RouteReport {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(env.Dir, explore.ReportFile))
	require.NoError(t, err)
	var rep explore.Report
	require.NoError(t, json.Unmarshal(raw, &rep))
	routes := map[string]explore.RouteReport{}
	for _, r := range rep.Routes {
		routes[r.Route] = r
	}
	return routes
}
