package analysis_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/adapters"
	"github.com/camtordev/bunji/internal/analysis"
	"github.com/camtordev/bunji/internal/analysis/adapter"
	"github.com/camtordev/bunji/internal/analysis/stack"
	"github.com/camtordev/bunji/internal/analysis/treesitter"
	"github.com/camtordev/bunji/internal/ingest"
	"github.com/camtordev/bunji/internal/ingest/ingesttest"
	"github.com/camtordev/bunji/internal/pipeline"
)

// stageFacts runs the analysis of a project with some extractors and returns the values of facts.json by "<subject>
// <predicate>".
func stageFacts(t *testing.T, files map[string]string, extractors ...analysis.Extractor) map[string][]string {
	t.Helper()
	repo := ingesttest.NewRepo(t)
	for name, content := range files {
		repo.Write(name, content)
	}
	repo.Commit("app")
	ing, err := ingest.New(ingest.Options{ToolVersion: "test-1"})
	require.NoError(t, err)
	source := ingest.Source{Path: repo.Dir, Ref: "HEAD"}
	id, err := ing.Identify(context.Background(), source)
	require.NoError(t, err)
	ws, err := pipeline.NewWorkspace(filepath.Join(t.TempDir(), id.Key))
	require.NoError(t, err)
	detector, err := stack.NewEmbedded()
	require.NoError(t, err)
	orch, err := pipeline.New(pipeline.Config{Workspace: ws,
		Stages: []pipeline.Stage{ingest.NewStage(ing, source, id), analysis.NewStage(detector, extractors...)}})
	require.NoError(t, err)
	_, err = orch.Run(context.Background())
	require.NoError(t, err)
	path := filepath.Join(ws.Root(), analysis.StageName, analysis.FactsFileName)
	require.FileExists(t, path)
	facts, err := analysis.ReadFacts(path)
	require.NoError(t, err)
	got := map[string][]string{}
	for _, f := range facts {
		got[f.Subject+" "+f.Predicate] = append(got[f.Subject+" "+f.Predicate], f.Value)
	}
	return got
}

// HU-ANA-02, CA-ANA-02.2: the guards of a Gin application are facts of its analysis, beside the routes.
func TestANA02_2_GinGuardsAreFacts(t *testing.T) {
	got := stageFacts(t, map[string]string{
		"go.mod": "module example.com/app\n\ngo 1.22\n\nrequire github.com/gin-gonic/gin v1.10.0\n",
		"main.go": "package main\n\nimport \"github.com/gin-gonic/gin\"\n\n" +
			"func auth(c *gin.Context) { c.AbortWithStatus(401) }\n\n" +
			"func main() {\n\tr := gin.Default()\n\tr.GET(\"/open\", nil)\n\tr.GET(\"/me\", auth, nil)\n}\n",
	})
	assert.Equal(t, map[string][]string{"route:GET /me route.middleware": {"main.auth"}}, got)
}

// HU-ANA-04, CA-ANA-04.1: the filter chain of Spring Security protects the routes by their full path, with the one of
// the class, and what a service checks by hand joins the rules of the form.
func TestANA04_1_SpringGuardsAndChecksAreFacts(t *testing.T) {
	list, problems := adapter.Load(adapters.Files())
	require.Empty(t, problems)
	extractor, problems := treesitter.New(list, nil)
	require.Empty(t, problems)
	const src = "server/src/main/java/"
	got := stageFacts(t, map[string]string{
		"server/pom.xml": "<project><artifactId>spring-boot-starter-web</artifactId></project>",
		src + "Security.java": "class Security {\n  void configure(HttpSecurity http) {\n    http.authorizeRequests()" +
			".antMatchers(\"/join/**\").permitAll().anyRequest().authenticated();\n  }\n}\n",
		src + "Join.java": "@RequestMapping(\"/join\")\nclass Join {\n  @PostMapping(\"/now\")\n" +
			"  String now(@Valid Person person) { return service.add(person); }\n}\n",
		src + "Pets.java": "@RequestMapping(\"/pets\")\nclass Pets {\n  @GetMapping(\"/all\")\n" +
			"  String all() {}\n}\n",
		src + "Person.java": "class Person {\n  @NotBlank\n  private String email;\n}\n",
		src + "Service.java": "class Service {\n  String add(Person p) {\n    if (repo.existsByEmail(p.getEmail()))" +
			" throw new Taken();\n    return \"\";\n  }\n}\n",
	}, extractor)

	assert.Equal(t, []string{"Pets@all"}, got["route:GET /pets/all route"])
	assert.Equal(t, []string{"authenticated"}, got["route:GET /pets/all route.middleware"])
	assert.Equal(t, []string{"Join@now"}, got["route:POST /join/now route"])
	assert.NotContains(t, got, "route:POST /join/now route.middleware")
	assert.Equal(t, []string{""}, got["field:Person.email rule:unique"])
}

// HU-ANA-03, CA-ANA-04.1: what a handler of Express checks by hand joins the route with its full path, the one of the
// file where it is mounted.
func TestANA03_ExpressChecksAreFacts(t *testing.T) {
	files := map[string]string{
		"package.json": `{"scripts":{"start":"node app.js"},"dependencies":{"express":"4"}}`,
		"app.js":       "const users = require('./routes/users');\napp.use('/users', users);\n",
		"routes/users.js": "const router = require('express').Router();\nrouter.post('/register', (req, res) => {\n" +
			"  if (req.body.password.length < 6) return res.render('register', { error: 'Short' });\n});\n" +
			"module.exports = router;\n",
	}
	const scope = "routes/users:2:POST/register"
	assert.Equal(t, map[string][]string{"field:" + scope + ".password rule:minLength": {"6"},
		"route:POST /users/register route.form": {scope}}, stageFacts(t, files))

	files["package.json"] = `{"scripts":{"start":"node app.js"},"dependencies":{"fastify":"4"}}`
	assert.Empty(t, stageFacts(t, files), "not Express")
}
