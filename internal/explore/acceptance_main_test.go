//go:build acceptance

package explore_test

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/execution"
	"github.com/camtordev/bunji/internal/execution/executiontest"
	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/explore/chrome/chrometest"
	"github.com/camtordev/bunji/internal/seed"
)

// A started fixture is shared by the tests of the package and stopped by TestMain.
type started struct {
	once sync.Once
	key  string
	eng  *execution.Engine
	sys  *execution.System
	plan *execution.Plan
	src  string
	err  error
}

var fixtures = map[string]*started{
	"f-demo": {key: "expdemo"}, "f-inc": {key: "expinc"}, "f-lar": {key: "explar"}, "f-rs": {key: "exprs"},
	"f-inj": {key: "expinj"},
}

func TestMain(m *testing.M) {
	code := m.Run()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	for _, f := range fixtures {
		if f.sys != nil {
			_ = f.eng.Stop(ctx, f.sys)
		}
		if f.src != "" {
			removeImages(ctx, execution.ProjectName(f.key))
			_ = os.RemoveAll(filepath.Dir(f.src))
		}
	}
	os.Exit(code)
}

func removeImages(ctx context.Context, project string) {
	out, err := exec.CommandContext(ctx, "docker", "images", "-q", "--filter", "reference=bunji/"+project+"-*").
		Output()
	if err != nil || len(strings.TrimSpace(string(out))) == 0 {
		return
	}
	_ = exec.CommandContext(ctx, "docker", append([]string{"image", "rm", "-f"}, strings.Fields(string(out))...)...).
		Run()
}

func longCtx(t *testing.T) context.Context {
	t.Helper()
	c, cancel := context.WithTimeout(context.Background(), 25*time.Minute)
	t.Cleanup(cancel)
	return c
}

// start builds and starts a fixture once, through the execution module with the session build
// workaround when its variables are set (never in CI).
func start(t *testing.T, name string) *started {
	t.Helper()
	f := fixtures[name]
	f.once.Do(func() {
		tmp, err := os.MkdirTemp("", "bunji-explore-")
		if err != nil {
			f.err = err
			return
		}
		f.src = filepath.Join(tmp, name)
		root := executiontest.RepoRoot(t)
		if f.err = os.CopyFS(f.src, os.DirFS(filepath.Join(root, "testdata", "fixtures", name))); f.err != nil {
			return
		}
		logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn}))
		f.eng = execution.New(execution.Deps{Patcher: executiontest.SessionPatcher(), Logger: logger})
		p := execution.Project{Key: f.key, SrcDir: f.src, WorkDir: filepath.Join(tmp, "execution")}
		if f.plan, f.err = f.eng.Prepare(longCtx(t), p); f.err != nil {
			return
		}
		f.sys, f.err = f.eng.Start(longCtx(t), f.plan)
	})
	require.NoError(t, f.err, "start %s", name)
	return f
}

// seedUsers runs the seed stage logic of the fixture and returns the roles with their users.
func seedUsers(t *testing.T, f *started, roles []seed.Role) []explore.Role {
	t.Helper()
	rep, err := seed.New(seed.Deps{}).Prepare(longCtx(t), seed.Input{System: f.sys, SrcDir: f.src, Roles: roles})
	require.NoError(t, err)
	var out []explore.Role
	for _, u := range rep.Users {
		out = append(out, explore.Role{Name: u.Role, Login: u.Login, Password: u.Password})
	}
	return out
}

// exploreFixture explores a started fixture with the browser of the tests.
func exploreFixture(t *testing.T, f *started, in explore.Input) *explore.Result {
	t.Helper()
	ctx := longCtx(t)
	session, err := chrometest.Launcher(chromeOptions()).Launch(ctx, explore.TargetOf(f.sys, f.plan.Recipe))
	require.NoError(t, err)
	defer func() { require.NoError(t, session.Close(context.Background())) }()
	in.BaseURL = session.BaseURL()
	in.AnalysisKey = f.key
	res, err := explore.New(explore.Deps{Browser: session}).Explore(ctx, in)
	require.NoError(t, err)
	return res
}

// demoRoles are the roles of the config.yml of F-DEMO; its users exist in the app seed.
func demoRoles() []seed.Role {
	return []seed.Role{
		{Name: "admin", Users: []seed.User{{Login: "admin@f-demo.test", Password: "demo-admin"}}},
		{Name: "staff", Users: []seed.User{{Login: "staff@f-demo.test", Password: "demo-staff"}}},
	}
}

var demoResult struct {
	once sync.Once
	res  *explore.Result
}

// demo explores F-DEMO with both roles once and shares the result.
func demo(t *testing.T) *explore.Result {
	t.Helper()
	f := start(t, "f-demo")
	demoResult.once.Do(func() {
		demoResult.res = exploreFixture(t, f, explore.Input{Roles: seedUsers(t, f, demoRoles())})
	})
	require.NotNil(t, demoResult.res)
	return demoResult.res
}

// documentVisits counts the page loads of path: GET requests of documents.
func documentVisits(res *explore.Result, path string) int {
	n := 0
	for _, rec := range res.Network {
		if rec.Request.Type == "Document" && rec.Request.Method == "GET" && rec.Request.URL == path {
			n++
		}
	}
	return n
}

func logins(res *explore.Result) string {
	var b strings.Builder
	for _, l := range res.Report.Logins {
		fmt.Fprintf(&b, "%s ok=%v %s; ", l.Role, l.OK, l.Error)
	}
	return b.String()
}
