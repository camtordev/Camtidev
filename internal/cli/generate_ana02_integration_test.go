//go:build integration

package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/analysis"
	"github.com/camtordev/bunji/internal/analysis/introspect"
	"github.com/camtordev/bunji/internal/cli"
	"github.com/camtordev/bunji/internal/model"
)

type introspectReport struct {
	Components []introspect.ComponentReport `json:"components"`
}

func readIntrospection(t *testing.T, workspace string) (introspectReport, []analysis.Fact) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(workspace, introspect.StageName, introspect.ReportFileName))
	require.NoError(t, err)
	var rep introspectReport
	require.NoError(t, json.Unmarshal(data, &rep))
	facts, err := analysis.ReadFacts(filepath.Join(workspace, introspect.StageName, introspect.FactsFileName))
	require.NoError(t, err)
	return rep, facts
}

// T-ANA-02.1: with F-LAR running, the framework lists the routes; as many route facts as entries in the
// output of php artisan route:list --json, which the stage keeps as evidence.
func TestANA02_1_LaravelRoutesFromArtisan(t *testing.T) {
	repo := fixtureRepo(t, "f-lar", fincConfig, nil)
	h := sandboxGenerate(t, t.TempDir())
	code := h.run("generate", "--path", repo, "--json")
	out := decodeGenerate(t, h)
	require.Equal(t, cli.ExitOK, code, h.stderr.String())
	rep, facts := readIntrospection(t, out.Workspace)
	var web *introspect.ComponentReport
	for i := range rep.Components {
		if rep.Components[i].Framework == "laravel" {
			web = &rep.Components[i]
		}
	}
	require.NotNil(t, web, "%+v", rep)
	require.Equal(t, introspect.OriginIntrospection, web.Origin, web.Error)
	listed, err := os.ReadFile(filepath.Join(out.Workspace, introspect.StageName, introspect.EvidenceDirName,
		introspect.EvidenceFolder, web.Component+"-routes.json"))
	require.NoError(t, err)
	var entries []introspect.Route
	require.NoError(t, json.Unmarshal(listed, &entries))
	n := 0
	for _, f := range facts {
		if f.Predicate == "route" && f.Origin == model.OriginIntrospection {
			n++
		}
	}
	assert.Positive(t, n)
	assert.Equal(t, len(entries), n)
	assert.Equal(t, web.Routes, n)
}

// T-ANA-02.2: the Spring backend of F-RS has no introspection; its routes stay the static ones.
func TestANA02_2_SpringKeepsStaticRoutes(t *testing.T) {
	repo := fixtureRepo(t, "f-rs", fincConfig, nil)
	h := sandboxGenerate(t, t.TempDir())
	code := h.run("generate", "--path", repo, "--json")
	out := decodeGenerate(t, h)
	require.Equal(t, cli.ExitOK, code, h.stderr.String())
	rep, facts := readIntrospection(t, out.Workspace)
	assert.Empty(t, facts)
	for _, c := range rep.Components {
		assert.Equal(t, introspect.OriginStatic, c.Origin, c.Component)
	}
	static, err := analysis.ReadFacts(filepath.Join(out.Workspace, analysis.StageName, analysis.FactsFileName))
	require.NoError(t, err)
	n := 0
	for _, f := range static {
		if f.Predicate == "route" {
			n++
			assert.Equal(t, model.OriginStatic, f.Origin)
		}
	}
	assert.Positive(t, n, "the static analysis found the routes of the backend")
}
