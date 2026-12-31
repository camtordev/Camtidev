package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/bto"
	"github.com/camtordev/bunji/internal/ingest"
	"github.com/camtordev/bunji/internal/live"
	"github.com/camtordev/bunji/internal/model"
	"github.com/camtordev/bunji/internal/review"
)

func seenShop() *live.Result {
	page := func(p string, es ...live.Element) *live.Page {
		return &live.Page{Path: p, Title: p, Capture: p[1:] + ".png", Elements: es}
	}
	link := func(to string) live.Element {
		return live.Element{Role: "link", Name: "to " + to, GoesTo: to, Roles: []string{"admin"}}
	}
	return &live.Result{Roles: []string{live.Public, "admin"}, Home: map[string]string{"admin": "/customers"},
		Pages: map[string]*live.Page{"/customers": page("/customers", link("/payroll"), link("/help")),
			"/payroll": page("/payroll"), "/help": page("/help"), "/vault": page("/vault")},
		Access:   map[string]map[string]int{"/customers": {"admin": 200}, "/payroll": {"admin": 200}},
		Captures: map[string][]byte{"customers.png": {1}, "payroll.png": {2}, "help.png": {3}, "vault.png": {4}},
		Avoided:  []string{"/customers/{id}/drop"}}
}

// The brain joins the code with the visit, and what the dev hid or excluded is in no part of it.
func TestBrainStageJoinsTheCodeWithTheVisit(t *testing.T) {
	ws := reviewWorkspace(t)
	src := ws.ArtifactPath(ingest.SourceArtifact())
	require.NoError(t, os.MkdirAll(filepath.Join(src, "templates"), 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(src, "templates", "customers.html"),
		[]byte("<h1>Customers</h1>"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(src, "app.py"), []byte("from flask import Flask, render_template\n"+
		"app = Flask(__name__)\n@app.route('/customers')\ndef c():\n    "+
		"return render_template('customers.html')\n"), 0o600))
	writeJSONFile(t, ws.ArtifactPath(lookArtifact()), look{App: seenShop()})
	d := review.New()
	require.NoError(t, d.SetVisibility(model.ScreenID("/payroll", "GET"), model.VisibilityHidden))
	decisions := review.Path(t.TempDir())
	require.NoError(t, review.Save(decisions, d))

	s := brainStage{stage: brainStageName, file: brainFile, seen: true, name: "shop", lang: "es", html: true,
		hidden: hider{exclude: []string{"/vault"}, decisions: decisions}}
	require.NoError(t, runStage(t, ws, s))

	data, err := os.ReadFile(filepath.Join(ws.StageDir(brainStageName), brainFile))
	require.NoError(t, err)
	b, err := bto.Decode(data)
	require.NoError(t, err)
	assert.Equal(t, bto.Both, b.ByID()["screen:/customers"].Status)
	assert.Equal(t, bto.App, b.ByID()["screen:/help"].Status)
	all, err := json.Marshal(b)
	require.NoError(t, err)
	page, err := os.ReadFile(filepath.Join(ws.StageDir(brainStageName), brainFile+brainPageExt))
	require.NoError(t, err)
	for _, private := range []string{"payroll", "vault"} {
		assert.NotContains(t, string(all), private)
		assert.NotContains(t, string(page), private)
	}
	assert.Contains(t, string(all), "/customers/{id}/drop", "what was not opened is said")
}

// A system that started and could not be visited gives the brain of its code, and it says so.
func TestBrainStageSaysThatTheSystemWasNotVisited(t *testing.T) {
	ws := reviewWorkspace(t)
	require.NoError(t, os.MkdirAll(ws.ArtifactPath(ingest.SourceArtifact()), 0o750))
	writeJSONFile(t, ws.ArtifactPath(lookArtifact()), look{})
	require.NoError(t, runStage(t, ws, brainStage{stage: brainStageName, file: brainFile, seen: true, name: "x"}))
	data, err := os.ReadFile(filepath.Join(ws.StageDir(brainStageName), brainFile))
	require.NoError(t, err)
	b, err := bto.Decode(data)
	require.NoError(t, err)
	assert.Contains(t, b.Manifest.Missing, "the system started but could not be visited")
	assert.False(t, b.Manifest.Sources["app"])
}

func TestBrainProjectName(t *testing.T) {
	for repo, want := range map[string]string{
		"https://github.com/acme/shop.git": "shop", "file:///tmp/runs/f-demo": "f-demo", "/srv/app/": "app", "": "",
		"https://user:secret@example.com/acme/shop.git": "shop",
	} {
		assert.Equal(t, want, projectName(repo), repo)
	}
}
