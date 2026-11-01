package cascade_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/camtidev/internal/execution/cascade"
)

func TestDetectLaravel(t *testing.T) {
	src := project(t, map[string]string{
		"composer.json":          `{"require":{"laravel/framework":"^13.0"}}`,
		"package.json":           `{"devDependencies":{"vite":"7"}}`,
		".env.example":           "DB_CONNECTION=mysql\nMAIL_MAILER=smtp\n",
		"vendor/x/composer.json": `{}`,
	})
	rep, err := cascade.Detect(src)
	require.NoError(t, err)
	assert.Equal(t, []cascade.Component{{Path: ".", Language: "php", Framework: "laravel", Port: 8080}}, rep.Components)
	assert.Equal(t, []string{"mysql"}, rep.Databases)
	assert.True(t, rep.Mail)
	assert.Empty(t, rep.ComposeFile)
}

func TestDetectReactSpring(t *testing.T) {
	src := project(t, map[string]string{
		"frontend/package.json": `{"dependencies":{"react":"19"},"devDependencies":{"vite":"7"}}`,
		"backend/pom.xml":       `<artifactId>spring-boot-starter-web</artifactId><artifactId>postgresql</artifactId>`,
		"backend/src/main/resources/application.properties": "server.port=${PORT:8081}\n",
	})
	rep, err := cascade.Detect(src)
	require.NoError(t, err)
	require.Len(t, rep.Components, 2)
	assert.Equal(t, cascade.Component{Path: "frontend", Language: "javascript", Framework: "vite", Port: 8080},
		rep.Components[0], "the frontend comes first: it serves the web interface")
	assert.Equal(t, cascade.Component{Path: "backend", Language: "java", Framework: "spring", Port: 8081},
		rep.Components[1])
	assert.Equal(t, []string{"postgresql"}, rep.Databases)
}

func TestDetectCompose(t *testing.T) {
	rep, err := cascade.Detect(project(t, map[string]string{"compose.yaml": "services: {}\n"}))
	require.NoError(t, err)
	assert.Equal(t, "compose.yaml", rep.ComposeFile)
	rep, err = cascade.Detect(project(t, map[string]string{
		".devcontainer/devcontainer.json": `{"dockerComposeFile": "docker-compose.yml"}`}))
	require.NoError(t, err)
	assert.Equal(t, ".devcontainer/docker-compose.yml", rep.ComposeFile)
}
