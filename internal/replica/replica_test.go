package replica_test

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/camtidev/internal/agent"
	"github.com/camtordev/camtidev/internal/i18n"
	"github.com/camtordev/camtidev/internal/model"
	"github.com/camtordev/camtidev/internal/model/modeltest"
	"github.com/camtordev/camtidev/internal/replica"
)

// session returns a client already inside the replica.
func (e *env) session() *http.Client {
	c := e.client()
	_, secret := e.token("test")
	require.Equal(e.t, http.StatusSeeOther, e.enter(c, secret))
	return c
}

func body(t *testing.T, resp *http.Response) string {
	t.Helper()
	data, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	return string(data)
}

var configRe = regexp.MustCompile(`<script type="application/json" id="camtidev-config">(.*?)</script>`)

// pageConfig extracts the injected configuration of a page.
func pageConfig(t *testing.T, page string) map[string]any {
	t.Helper()
	m := configRe.FindStringSubmatch(page)
	require.Len(t, m, 2, page)
	var cfg map[string]any
	require.NoError(t, json.Unmarshal([]byte(m[1]), &cfg))
	return cfg
}

func TestREP08_1_WidgetInjectedInHTML(t *testing.T) {
	var seenCookie, seenAuth string
	up := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenCookie, seenAuth = r.Header.Get("Cookie"), r.Header.Get("Authorization")
		switch r.URL.Path {
		case "/data.json":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"a":1}`))
		case "/gz":
			w.Header().Set("Content-Type", "text/html")
			w.Header().Set("Content-Encoding", "gzip")
			zw := gzip.NewWriter(w)
			_, _ = zw.Write([]byte("<html><head></head><body>gz</body></html>"))
			_ = zw.Close()
		case "/go":
			http.Redirect(w, r, "http://"+r.Host+"/customers?x=1", http.StatusFound)
		default:
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte("<!doctype html><html><HEAD><title>App</title></HEAD><body>x</body></html>"))
		}
	})
	e := newEnv(t, envOptions{upstream: up})
	c := e.session()
	req, _ := http.NewRequest(http.MethodGet, e.server.URL+"/customers", nil)
	req.AddCookie(&http.Cookie{Name: "app_session", Value: "keep"})
	resp, err := c.Do(req)
	require.NoError(t, err)
	page := body(t, resp)
	assert.Contains(t, page, `<script src="/__camtidev/widget.js" defer data-camtidev=""></script></HEAD>`)
	assert.Contains(t, page, `href="/__camtidev/widget.css"`)
	assert.Equal(t, "app_session=keep", seenCookie, "the replica cookie never reaches the app")
	assert.Empty(t, seenAuth)

	assert.Equal(t, `{"a":1}`, body(t, e.get(c, "/data.json")), "non-HTML untouched")
	gz := e.get(c, "/gz")
	assert.Empty(t, gz.Header.Get("Content-Encoding"))
	assert.Contains(t, body(t, gz), "widget.js")
	assert.Equal(t, "/customers?x=1", e.get(c, "/go").Header.Get("Location"), "redirect stays on the replica")
}

func TestREP08_InsertWithoutHead(t *testing.T) {
	up := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<body class="x"><p>hola</p></body>`))
	})
	e := newEnv(t, envOptions{upstream: up})
	page := body(t, e.get(e.session(), "/"))
	assert.True(t, strings.HasPrefix(page, `<body class="x"><link rel="stylesheet"`), page)
}

func TestREP07_1_BannerOnEveryPage(t *testing.T) {
	e := newEnv(t, envOptions{})
	c := e.session()
	for _, p := range []string{"/dashboard", "/customers", "/customers/create", "/customers/3", "/login", "/otra"} {
		cfg := pageConfig(t, body(t, e.get(c, p)))
		assert.Equal(t, "Entorno de demostración con datos ficticios", cfg["banner"], p)
		assert.Equal(t, replica.AskPath, cfg["api"])
		assert.NotEmpty(t, cfg["texts"].(map[string]any)["widget.title"])
	}
}

func TestREP07_2_SimulatedOrUnavailableIntegrations(t *testing.T) {
	m := modeltest.FLAR(t)
	m.Integrations = []model.Integration{
		{ID: model.IntegrationID("pay.example.com", model.IntegrationPayments), Host: "pay.example.com",
			Kind: model.IntegrationPayments, Simulated: true, Available: true},
		{ID: model.IntegrationID("maps.example.com", model.IntegrationMaps), Host: "maps.example.com",
			Kind: model.IntegrationMaps, Available: false},
	}
	e := newEnv(t, envOptions{model: m})
	cfg := pageConfig(t, body(t, e.get(e.session(), "/dashboard")))
	ints := cfg["integrations"].([]any)
	require.Len(t, ints, 2)
	assert.Equal(t, "pay.example.com", ints[0].(map[string]any)["host"])
	assert.Contains(t, ints[0].(map[string]any)["message"], "simulado")
	assert.Contains(t, ints[1].(map[string]any)["message"], "no está disponible")
}

func TestREP07_3_ScreenNotice(t *testing.T) {
	m := modeltest.FLAR(t)
	for i := range m.Screens {
		switch m.Screens[i].Route {
		case "/customers/create":
			m.Screens[i].Visibility = model.VisibilityInDevelopment
			m.Screens[i].DevMessage = map[string]string{"es": "El alta se publica el próximo mes."}
		case "/customers":
			m.Screens[i].Visibility = model.VisibilityWarning
		}
	}
	e := newEnv(t, envOptions{model: m})
	c := e.session()
	n := pageConfig(t, body(t, e.get(c, "/customers/create")))["notice"].(map[string]any)
	assert.Equal(t, "in_development", n["kind"])
	assert.Equal(t, "Pantalla en desarrollo", n["label"])
	assert.Equal(t, "El alta se publica el próximo mes.", n["message"])
	n = pageConfig(t, body(t, e.get(c, "/customers")))["notice"].(map[string]any)
	assert.Equal(t, "Advertencia", n["label"])
	assert.Nil(t, pageConfig(t, body(t, e.get(c, "/dashboard")))["notice"])
}

func TestAGE10_2_WidgetResourceHasRestrictiveCSP(t *testing.T) {
	e := newEnv(t, envOptions{})
	c := e.session()
	for _, p := range []string{replica.WidgetJSPath, replica.WidgetCSSPath} {
		resp := e.get(c, p)
		require.Equal(t, http.StatusOK, resp.StatusCode, p)
		csp := resp.Header.Get("Content-Security-Policy")
		assert.Contains(t, csp, "default-src 'none'", p)
		assert.Contains(t, csp, "script-src 'self'", p)
		assert.NotContains(t, csp, "unsafe-inline", p)
		assert.NotContains(t, csp, "unsafe-eval", p)
		assert.Equal(t, "nosniff", resp.Header.Get("X-Content-Type-Options"))
	}
}

func TestAGE_AskStreamsEvents(t *testing.T) {
	e := newEnv(t, envOptions{})
	e.agent.events = []agent.Event{{Type: agent.EventStatus, Message: "pensando"},
		{Type: agent.EventAnswer, Answer: &agent.Answer{Kind: agent.KindExplain, Text: "<script>x</script>"}}}
	c := e.session()
	resp, err := c.Post(e.server.URL+replica.AskPath, "application/json",
		strings.NewReader(`{"text":"¿qué es?","path":"/customers","selection":{"role":"textbox","name":"Correo"}}`))
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	assert.Equal(t, "text/event-stream; charset=utf-8", resp.Header.Get("Content-Type"))
	assert.Contains(t, resp.Header.Get("Content-Security-Policy"), "default-src 'none'")
	var types []string
	sc := bufio.NewScanner(resp.Body)
	for sc.Scan() {
		if ev, ok := strings.CutPrefix(sc.Text(), "event: "); ok {
			types = append(types, ev)
		}
	}
	assert.Equal(t, []string{"status", "answer"}, types)
	require.Len(t, e.agent.asked, 1)
	assert.Equal(t, "/customers", e.agent.asked[0].Path)
	assert.Equal(t, "Correo", e.agent.asked[0].Selection.Name)

	bad, err := c.Post(e.server.URL+replica.AskPath, "application/json", strings.NewReader(`{`))
	require.NoError(t, err)
	_ = bad.Body.Close()
	assert.Equal(t, http.StatusBadRequest, bad.StatusCode)
	get := e.get(c, replica.AskPath)
	assert.Equal(t, http.StatusNotFound, get.StatusCode, "questions only by POST")
}

func TestReplicaConfig(t *testing.T) {
	cfg, err := replica.ParseConfig([]byte("version: 1\nrole: admin\nllm:\n  provider: anthropic\n  model: m\n"))
	require.NoError(t, err)
	assert.Equal(t, "es", cfg.Language)
	assert.Equal(t, replica.DefaultRequestsPerMinute, cfg.Access.RequestsPerMinute)
	assert.Equal(t, cfg.Access.RequestsPerMinute, cfg.Access.Burst)
	assert.Equal(t, "ANTHROPIC_API_KEY", cfg.LLM.APIKeyEnv)

	for _, bad := range []string{"version: 2\n", "version: 1\napi_key: sk-123\n",
		"version: 1\nllm:\n  provider: x\n  model: m\n",
		"version: 1\naccess:\n  basic_auth:\n    user: u\n    password: p\n", ": :"} {
		_, err := replica.ParseConfig([]byte(bad))
		require.ErrorIs(t, err, replica.ErrInvalidConfig, bad)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "replica.yml")
	require.NoError(t, os.WriteFile(path, []byte("version: 1\nstate_db: state/r.db\n"), 0o600))
	cfg, err = replica.LoadConfig(path)
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(dir, "state/r.db"), cfg.StateDB)
}

func TestReplicaSchemaMatchesPublished(t *testing.T) {
	published, err := os.ReadFile("../../schemas/replica.schema.json")
	require.NoError(t, err)
	embedded, err := os.ReadFile("config.schema.json")
	require.NoError(t, err)
	assert.True(t, bytes.Equal(published, embedded), "schemas/replica.schema.json and its embedded copy differ")
}

func TestReplicaLocales(t *testing.T) {
	catalog, err := i18n.New(replica.Locales())
	require.NoError(t, err)
	assert.Equal(t, []string{"en", "es"}, catalog.Languages())
	assert.Equal(t, catalog.Keys("es"), catalog.Keys("en"))
	verbs := regexp.MustCompile(`%[-+# 0]*[0-9]*(\.[0-9]+)?[a-zA-Z%]`)
	for _, k := range catalog.Keys("es") {
		assert.Equal(t, verbs.FindAllString(catalog.T("es", k), -1), verbs.FindAllString(catalog.T("en", k), -1), k)
	}
}
