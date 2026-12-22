package sandbox_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v3"

	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

const twoServices = `services:
  db:
    image: postgres:17-alpine
    ports: ["5432:5432"]
  web:
    image: nginx:1.27-alpine
    ports:
      - "8080:80"
      - target: 443
        published: 8443
  worker:
    image: busybox
`

// TestEJE01_WebServiceAndPort identifies the web service among several (CA-EJE-01.2).
func TestEJE01_WebServiceAndPort(t *testing.T) {
	pc, err := sandbox.ParseProjectCompose([]byte(twoServices))
	require.NoError(t, err)
	assert.Equal(t, map[string][]int{"db": {5432}, "web": {80, 443}, "worker": nil}, pc.Services)
	web, port, ok := pc.WebService()
	require.True(t, ok)
	assert.Equal(t, "web", web)
	assert.Equal(t, 80, port)

	out, err := sandbox.RenderOverride(pc, web, port, "run-1")
	require.NoError(t, err)
	text := string(out)
	assert.Contains(t, text,
		"\"web\":\n    labels:\n      bunji.run: \"run-1\"\n    ports: !override\n      - \"127.0.0.1::80\"")
	assert.Contains(t, text, "\"db\":\n    labels:\n      bunji.run: \"run-1\"\n    ports: !reset []")
	assert.NotContains(t, text, "worker\":\n    labels:\n      bunji.run: \"run-1\"\n    ports")
}

func TestWebServiceByPortWhenNamesUnknown(t *testing.T) {
	pc, err := sandbox.ParseProjectCompose([]byte("services:\n  cache: {image: redis, ports: ['6379']}\n" +
		"  site: {image: nginx, ports: ['127.0.0.1:9000:3000/tcp']}\n"))
	require.NoError(t, err)
	web, port, _ := pc.WebService()
	assert.Equal(t, "site", web)
	assert.Equal(t, 3000, port)
}

func TestRenderRecipe(t *testing.T) {
	db, _ := sandbox.DatabaseService("mysql")
	rc := recipe.Recipe{Method: recipe.MethodRailpack, Services: []recipe.Service{db, sandbox.MailCatcher()},
		Components: []recipe.Component{{Name: "app", Path: ".", Image: "bunji/x-app:latest", Port: 8080,
			Command: "php artisan serve"}}}
	out, err := sandbox.RenderRecipe("bunji-x", "bunji-x", rc,
		map[string]map[string]string{"app": {"APP_NAME": "a$b"}})
	require.NoError(t, err)
	var cf struct {
		Name     string `yaml:"name"`
		Services map[string]struct {
			Image       string            `yaml:"image"`
			Environment map[string]string `yaml:"environment"`
			Ports       []string          `yaml:"ports"`
			Labels      map[string]string `yaml:"labels"`
			Command     []string          `yaml:"command"`
			DependsOn   map[string]struct {
				Condition string `yaml:"condition"`
			} `yaml:"depends_on"`
		} `yaml:"services"`
	}
	require.NoError(t, yaml.Unmarshal(out, &cf))
	app := cf.Services["app"]
	assert.Equal(t, "bunji-x", cf.Name)
	assert.Equal(t, "a$$b", app.Environment["APP_NAME"], "compose must not interpolate values")
	assert.Equal(t, []string{"127.0.0.1::8080"}, app.Ports)
	assert.Equal(t, "service_healthy", app.DependsOn["db"].Condition)
	assert.Equal(t, "service_started", app.DependsOn["mail"].Condition)
	assert.Equal(t, []string{"sh", "-c", "php artisan serve"}, app.Command)
	assert.Equal(t, "bunji-x", cf.Services["db"].Labels[sandbox.RunLabel])
	assert.Contains(t, cf.Services["db"].Image, "@sha256:", "services use images pinned by digest")
}

// TestWebServiceIgnoresACompositionOfOnlyDatabases: a compose file that starts only the databases of the project (the
// one of Spring PetClinic) has no web service, so the cascade goes on with Railpack instead of waiting for a
// database to answer HTTP.
func TestWebServiceIgnoresACompositionOfOnlyDatabases(t *testing.T) {
	pc, err := sandbox.ParseProjectCompose([]byte("services:\n  mysql: {image: mysql, ports: ['3306:3306']}\n" +
		"  postgres: {image: postgres, ports: ['5432:5432']}\n"))
	require.NoError(t, err)

	_, _, ok := pc.WebService()

	assert.False(t, ok)
}
