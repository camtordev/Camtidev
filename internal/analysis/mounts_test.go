package analysis_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/analysis"
	"github.com/camtordev/bunji/internal/analysis/mount"
	"github.com/camtordev/bunji/internal/analysis/stack"
	"github.com/camtordev/bunji/internal/ingest"
	"github.com/camtordev/bunji/internal/ingest/ingesttest"
	"github.com/camtordev/bunji/internal/model"
	"github.com/camtordev/bunji/internal/pipeline"
)

type fixedPrefixes map[string][]string

func (p fixedPrefixes) Prefixes(file string, _ int) []string { return p[file] }

func routeFact(subject, predicate, ref string) analysis.Fact {
	return analysis.Fact{Subject: subject, Predicate: predicate, Value: "h", Origin: model.OriginLLM,
		Evidence: []model.Evidence{{Kind: model.EvidenceLLM, Ref: ref}}}
}

// TestWithMounts_RewritesRoutesOfMountedFiles gives the route facts of a mounted file their full path and leaves
// the rest as they are (HU-ANA-04, CA-ANA-04.1).
func TestWithMounts_RewritesRoutesOfMountedFiles(t *testing.T) {
	facts := []analysis.Fact{
		routeFact("route:GET /login", "route", "app/auth/routes.py:5"),
		routeFact("route:POST /login", "route.middleware", "app/auth/routes.py:5"),
		routeFact("route:GET /auth/logout", "route", "app/auth/routes.py:9"),
		routeFact("route:GET /", "route", "app/main/routes.py:3"),
		routeFact("field:LoginForm.email", "required", "app/auth/routes.py:5"),
		{Subject: "route:GET /docs", Predicate: "route", Origin: model.OriginOpenAPI,
			Evidence: []model.Evidence{{Kind: model.EvidenceOpenAPI, Ref: "app/auth/routes.py:1"}}},
		routeFact("route:GET /:id", "route", "routes/users.js:2"),
	}
	prefixes := fixedPrefixes{"app/auth/routes.py": {"/auth"}, "routes/users.js": {"", "/users", "/v1/users"}}

	got, rewritten := analysis.WithMounts(facts, prefixes)

	subjects := make([]string, 0, len(got))
	for _, f := range got {
		subjects = append(subjects, f.Subject)
	}
	assert.Equal(t, []string{
		"route:GET /auth/login", "route:POST /auth/login", "route:GET /auth/logout", "route:GET /",
		"field:LoginForm.email", "route:GET /docs",
		"route:GET /:id", "route:GET /users/:id", "route:GET /v1/users/:id",
	}, subjects)
	assert.Equal(t, 4, rewritten)
	assert.Equal(t, "route.middleware", got[1].Predicate)
	assert.Equal(t, facts[0].Evidence, got[0].Evidence, "the evidence still points to the route file")
}

// TestWithMounts_NoMountNoChange leaves every fact as it is when no file is mounted.
func TestWithMounts_NoMountNoChange(t *testing.T) {
	facts := []analysis.Fact{routeFact("route:GET /login", "route", "app.py:4"),
		{Subject: "route:GET /x", Predicate: "route",
			Evidence: []model.Evidence{{Kind: model.EvidenceLLM, Ref: "bad"}}}}

	got, rewritten := analysis.WithMounts(facts, fixedPrefixes{})

	assert.Equal(t, facts, got)
	assert.Zero(t, rewritten)
}

// TestWithMounts_Blueprints rewrites the facts the LLM extractor gives for a Flask project with the table the
// scan builds from its source: the full path appears in the model and in the declared paths.
func TestWithMounts_Blueprints(t *testing.T) {
	dir := t.TempDir()
	write := func(rel, content string) {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		require.NoError(t, os.MkdirAll(filepath.Dir(p), 0o750))
		require.NoError(t, os.WriteFile(p, []byte(content), 0o600))
	}
	write("app/__init__.py",
		"from app.auth import bp as auth_bp\napp.register_blueprint(auth_bp, url_prefix='/auth')\n")
	write("app/auth/__init__.py", "bp = Blueprint('auth', __name__)\n")
	write("app/auth/routes.py", "from app.auth import bp\n\n@bp.route('/login')\ndef login(): pass\n")
	table, err := mount.Scan(context.Background(), dir)
	require.NoError(t, err)

	login := routeFact("route:GET /login", "route", "app/auth/routes.py:3")
	got, _ := analysis.WithMounts([]analysis.Fact{login}, table)

	assert.Equal(t, []string{"/auth/login"}, analysis.DeclaredPaths(got))
	claims, _ := analysis.ToModel(got, &model.Model{})
	require.Len(t, claims, 1)
	assert.Equal(t, model.ScreenID("/auth/login", "GET"), claims[0].Subject)
}

// TestStage_WritesMountedRoutes runs the analysis stage on a copy with a Flask blueprint: facts.json holds the
// route with the prefix of its blueprint.
func TestStage_WritesMountedRoutes(t *testing.T) {
	repo := ingesttest.NewRepo(t)
	repo.Write("requirements.txt", "flask==3.0\n")
	repo.Write("app/__init__.py", "from .auth import auth\napp.register_blueprint(auth, url_prefix='/auth')\n")
	repo.Write("app/auth/__init__.py", "auth = Blueprint('auth', __name__)\n")
	repo.Write("app/auth/views.py", "from . import auth\n\n@auth.route('/login')\ndef login(): pass\n")
	repo.Commit("flask")
	ing, err := ingest.New(ingest.Options{ToolVersion: "test-1"})
	require.NoError(t, err)
	source := ingest.Source{Path: repo.Dir, Ref: "HEAD"}
	id, err := ing.Identify(context.Background(), source)
	require.NoError(t, err)
	ws, err := pipeline.NewWorkspace(filepath.Join(t.TempDir(), id.Key))
	require.NoError(t, err)
	detector, err := stack.NewEmbedded()
	require.NoError(t, err)
	extractor := factsExtractor{routeFact("route:GET /login", "route", "app/auth/views.py:3")}
	orch, err := pipeline.New(pipeline.Config{Workspace: ws,
		Stages: []pipeline.Stage{ingest.NewStage(ing, source, id), analysis.NewStage(detector, extractor)}})
	require.NoError(t, err)

	_, err = orch.Run(context.Background())

	require.NoError(t, err)
	facts, err := analysis.ReadFacts(filepath.Join(ws.Root(), analysis.StageName, analysis.FactsFileName))
	require.NoError(t, err)
	require.Len(t, facts, 1)
	assert.Equal(t, "route:GET /auth/login", facts[0].Subject)
}

type factsExtractor []analysis.Fact

func (e factsExtractor) Extract(context.Context, string, analysis.StackReport) (analysis.Extraction, error) {
	return analysis.Extraction{Facts: e}, nil
}
