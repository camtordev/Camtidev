//go:build acceptance

package replica_test

import (
	"context"
	"encoding/json"
	"io/fs"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/i18n"
	"github.com/camtordev/bunji/internal/agent"
	"github.com/camtordev/bunji/internal/cli"
	"github.com/camtordev/bunji/internal/execution"
	"github.com/camtordev/bunji/internal/execution/executiontest"
	"github.com/camtordev/bunji/internal/explore/chrome"
	"github.com/camtordev/bunji/internal/explore/chrome/chrometest"
	ci18n "github.com/camtordev/bunji/internal/i18n"
	"github.com/camtordev/bunji/internal/ingest"
	"github.com/camtordev/bunji/internal/ingest/ingesttest"
	"github.com/camtordev/bunji/internal/llm"
	"github.com/camtordev/bunji/internal/llm/llmtest"
	"github.com/camtordev/bunji/internal/model"
	"github.com/camtordev/bunji/internal/replica"
	"github.com/camtordev/bunji/internal/seed"
)

type genClock struct{ t time.Time }

func (c genClock) Now() time.Time { return c.t }

// demoRepo commits a copy of F-DEMO, with its config.yml, to a new git repository.
func demoRepo(t *testing.T) string {
	t.Helper()
	src := executiontest.Fixture(t, "f-demo")
	r := ingesttest.NewRepo(t)
	require.NoError(t, filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, path)
		r.Write(filepath.ToSlash(rel), string(data))
		return nil
	}))
	r.Commit("fixture f-demo")
	return r.Dir
}

// generated runs `bunji generate --keep-running` on F-DEMO and returns the workspace and the URL
// of the system, which keeps running until the test ends.
func generated(t *testing.T) (string, string) {
	t.Helper()
	ing, err := ingest.New(ingest.Options{ToolVersion: "test-1"})
	require.NoError(t, err)
	cache := t.TempDir()
	catalog, err := ci18n.New(i18n.Files())
	require.NoError(t, err)
	var stdout, stderr strings.Builder
	app := cli.New(cli.Deps{Out: &stdout, Err: &stderr, Translator: catalog, Lang: "es",
		Generator: cli.NewGenerator(cli.GeneratorDeps{
			Ingestor: ing, CacheDir: func() (string, error) { return cache, nil },
			Clock:    genClock{time.Date(2026, 11, 1, 9, 0, 0, 0, time.UTC)},
			Runner:   execution.New(execution.Deps{Patcher: executiontest.SessionPatcher()}),
			Seeder:   seed.New(seed.Deps{}),
			Launcher: chrometest.Launcher(chrome.Options{}),
		})})
	code := app.Run(context.Background(), []string{"generate", "--path", demoRepo(t), "--json", "--keep-running", "--replica"})
	var out struct{ Key, Workspace string }
	require.NoError(t, json.Unmarshal([]byte(stdout.String()), &out), stdout.String()+stderr.String())
	executiontest.RemoveProject(t, execution.ProjectName(out.Key))
	executiontest.RemoveImages(t, execution.ProjectName(out.Key))
	require.Equal(t, cli.ExitOK, code, stderr.String()+stdout.String())
	sys, err := execution.LoadSystem(filepath.Join(out.Workspace, execution.StageName, execution.SystemFile), nil)
	require.NoError(t, err)
	return out.Workspace, sys.URL
}

// demo is the replica of F-DEMO with a fake LLM, opened in a browser.
type demo struct {
	t        *testing.T
	m        *model.Model
	guide    *agent.Guide
	provider *llmtest.Provider
	replica  string
	upstream string
	// enter is the link with the token, which opens a session.
	enter string
	b     *browser
}

// edits prepares the published model as review would: a warning on /clientes and an edited
// description on /clientes/nuevo.
func edits(m *model.Model) {
	for i := range m.Screens {
		switch m.Screens[i].Route {
		case "/clientes":
			m.Screens[i].Visibility = model.VisibilityWarning
			m.Screens[i].DevMessage = map[string]string{"es": "La lista se está revisando."}
		case "/clientes/nuevo":
			if m.Screens[i].Descriptions == nil {
				m.Screens[i].Descriptions = map[string]string{}
			}
			m.Screens[i].Descriptions["es"] = "Alta de clientes nuevos (texto editado por el dev)."
		}
	}
	m.Integrations = append(m.Integrations, model.Integration{
		ID: model.IntegrationID("pagos.example.test", model.IntegrationPayments), Host: "pagos.example.test",
		Kind: model.IntegrationPayments, Simulated: true, Available: true})
}

func newDemo(t *testing.T) *demo {
	t.Helper()
	ctx := context.Background()
	ws, upstream := generated(t)
	store, err := model.NewStore()
	require.NoError(t, err)
	m, err := store.Load(ctx, filepath.Join(ws, "model"))
	require.NoError(t, err)
	edits(m)
	published := t.TempDir()
	require.NoError(t, store.Save(ctx, published, m), "the edited model is still valid")
	m, err = store.Load(ctx, published)
	require.NoError(t, err)

	catalog, err := ci18n.New(replica.Locales())
	require.NoError(t, err)
	p := llmtest.NewProvider("", nil)
	gw, err := llm.New(llm.Config{Model: "fake"}, llm.Deps{Provider: p})
	require.NoError(t, err)
	g, err := agent.New(agent.Config{Role: "admin", Lang: "es"}, agent.Deps{Model: m, Gateway: gw, Translator: catalog})
	require.NoError(t, err)
	acc, err := replica.OpenAccess(ctx, filepath.Join(t.TempDir(), "replica.db"), nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = acc.Close() })
	up, err := url.Parse(upstream)
	require.NoError(t, err)
	srv, err := replica.New(ctx, replica.Options{Upstream: up, Model: m, Config: replica.Config{Version: 1}},
		replica.Deps{Agent: g, Access: acc, Translator: catalog})
	require.NoError(t, err)
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	_, secret, err := acc.CreateToken(ctx, "acceptance")
	require.NoError(t, err)
	d := &demo{t: t, m: m, guide: g, provider: p, replica: ts.URL, upstream: upstream, b: newBrowser(t)}
	d.enter = ts.URL + replica.EnterPath + "?token=" + url.QueryEscape(secret)
	d.b.open(d.enter)
	return d
}

// record makes the fake LLM answer out to question q asked on path.
func (d *demo) record(q agent.Question, out any) {
	d.t.Helper()
	req, err := d.guide.Request(q)
	require.NoError(d.t, err)
	data, err := json.Marshal(out)
	require.NoError(d.t, err)
	d.provider.Record(llmtest.Prompt(req.System, req.Messages...), llmtest.Text(string(data)))
}

// login signs in through the login form of F-DEMO at base. The browser keeps cookies per host,
// not per port, so the session of the app may already be there.
func (d *demo) login(base string) {
	d.t.Helper()
	d.b.open(base + "/login")
	var onLogin bool
	d.b.eval(`location.pathname === '/login'`, &onLogin)
	if !onLogin {
		return
	}
	d.b.eval(`(() => { document.getElementById('f-email').value = 'admin@f-demo.test';
		document.getElementById('f-password').value = 'demo-admin';
		document.querySelector('form[action="/login"]').submit(); return true })()`, nil)
	d.b.waitFor(`location.pathname === '/panel' && document.readyState === 'complete'`, "panel after login")
}

func (d *demo) screen(route string) model.Screen {
	d.t.Helper()
	for _, s := range d.m.Screens {
		if s.Route == route {
			return s
		}
	}
	d.t.Fatalf("screen %s not in the model", route)
	return model.Screen{}
}

// TestReplicaFDemo is the end-to-end acceptance of the reduced MVP: generate F-DEMO, serve its
// model with bunji-replica behind a token, open the link in a browser and use the widget.
func TestReplicaFDemo(t *testing.T) {
	d := newDemo(t)
	d.b.waitFor(`location.pathname === '/login'`, "redirect to the login of the app")
	d.login(d.replica)
	steps := []struct {
		name string
		run  func(*testing.T)
	}{
		{"T-REP-07.1 and T-REP-08.1 banner and widget on every screen", d.bannerEverywhere},
		{"T-REP-07.3 screen notice", d.screenNotice},
		{"T-REP-07.2 integration notice (F-DEMO with a simulated host)", d.integrationNotice},
		{"T-REP-08.2 same console errors with and without widget", d.consoleErrors},
		{"T-REP-08.3 minimized across navigation", d.minimized},
		{"T-AGE-01.1 and T-AGE-01.2 guide with highlights", d.guideSteps},
		{"T-AGE-01.3 element not on the page", d.missingElement},
		{"T-AGE-03.1 field explanation", d.fieldExplanation},
		{"T-AGE-03.2 selected element", d.selectedElement},
		{"T-AGE-03.3 edited screen description", d.screenPurpose},
		{"T-AGE-04.2 abstention", d.abstention},
		{"T-AGE-10.1 sanitized output", d.sanitized},
	}
	for _, s := range steps {
		t.Run(s.name, func(t *testing.T) {
			d.t, d.b.t = t, t
			d.b.open(d.enter) // a new session: the questions of the others are not in its history (BL-012)
			start := time.Now()
			s.run(t)
			t.Logf("duration %d ms", time.Since(start).Milliseconds())
		})
	}
	d.t, d.b.t = t, t
}
