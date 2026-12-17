package sandbox_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v3"

	"github.com/camtordev/bunji/internal/execution/executiontest"
	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
	"github.com/camtordev/bunji/internal/simulators"
)

type trustOut struct {
	Services map[string]struct {
		Environment map[string]string `yaml:"environment"`
		Volumes     []string          `yaml:"volumes"`
		Command     []string          `yaml:"command"`
		DNS         []string          `yaml:"dns"`
	} `yaml:"services"`
}

func renderTrust(t *testing.T, rc recipe.Recipe, env map[string]string, iso *sandbox.Isolation) trustOut {
	t.Helper()
	data, err := sandbox.RenderIsolated("bunji-proj", "run-1", sandbox.WithEntryGateway(rc),
		map[string]map[string]string{"app": env}, iso)
	require.NoError(t, err)
	var out trustOut
	require.NoError(t, yaml.Unmarshal(data, &out))
	return out
}

func withSimulators() *sandbox.Isolation {
	return &sandbox.Isolation{TrustDir: "/ws/simulators/trust",
		Simulators: &sandbox.SimulatorsService{Image: "bunji-sim:t", Volumes: []string{"/ws/simulators:/sim"}}}
}

// T-SIM-01.2 (U): the component mounts the certificate and gets the variables of its language, and the project's
// own variables win.
func TestSIM01_2_ComponentTrustsTheAuthority(t *testing.T) {
	rc := railpackRecipe()
	rc.Components[0].Language = "node"
	out := renderTrust(t, rc, map[string]string{"NODE_EXTRA_CA_CERTS": "/own.pem"}, withSimulators())
	app := out.Services["app"]
	assert.Contains(t, app.Volumes, "/ws/simulators/trust/ca.pem:/etc/bunji/ca.pem:ro")
	assert.Equal(t, "/own.pem", app.Environment["NODE_EXTRA_CA_CERTS"], "a variable the project sets is kept")
	assert.Equal(t, "/etc/bunji/ca.pem", app.Environment["SSL_CERT_FILE"])
}

func TestSIM01_2_PHPMountsItsIni(t *testing.T) {
	out := renderTrust(t, railpackRecipe(), nil, withSimulators())
	assert.Contains(t, out.Services["app"].Volumes,
		"/ws/simulators/trust/99-bunji-ca.ini:/usr/local/etc/php/conf.d/99-bunji-ca.ini:ro")
}

func TestSIM01_2_JavaImportsTheAuthorityBeforeItsCommand(t *testing.T) {
	rc := railpackRecipe()
	rc.Components[0].Language, rc.Components[0].Command = "java", "java -jar app.jar"
	cmd := renderTrust(t, rc, nil, withSimulators()).Services["app"].Command
	require.Len(t, cmd, 3)
	assert.Contains(t, cmd[2], "keytool -importcert")
	assert.Contains(t, cmd[2], "&& java -jar app.jar")
}

// The services of the simulators and the DNS point at the same address, which the container learns by variable.
func TestSIM01_SimulatorsContainerKnowsItsAddress(t *testing.T) {
	out := renderTrust(t, railpackRecipe(), nil, withSimulators())
	sim := out.Services[sandbox.SimulatorsName]
	require.Len(t, out.Services["app"].DNS, 1)
	assert.Equal(t, out.Services["app"].DNS[0], sim.Environment[sandbox.SimulatorsIPEnv])
	assert.Contains(t, sim.Volumes, "/ws/simulators:/sim")
}

func TestSIM01_NoTrustWithoutSimulators(t *testing.T) {
	out := renderTrust(t, railpackRecipe(), nil, &sandbox.Isolation{TrustDir: "/x"})
	assert.Empty(t, out.Services["app"].Volumes)
	out = renderTrust(t, railpackRecipe(), nil, &sandbox.Isolation{Simulators: &sandbox.SimulatorsService{Image: "i"}})
	assert.Empty(t, out.Services["app"].Volumes, "no trust directory, nothing to mount")
}

// The names the simulators forward to are the ones the sandbox gives its components.
func TestSIM_DefaultComponentsMatchTheSandbox(t *testing.T) {
	c := simulators.DefaultComponents()
	assert.Equal(t, "http://oidc:8080", c[sandbox.OIDCService])
	assert.Equal(t, "http://s3:9090", c[sandbox.S3Service])
	assert.Equal(t, 8080, sandbox.OIDCPort)
	assert.Equal(t, 9090, sandbox.S3Port)
}

func TestEnsureSimulatorsImage(t *testing.T) {
	ctx := context.Background()
	find := func() (string, error) { return "", errors.New("not found") }

	have := &executiontest.Commander{}
	require.NoError(t, sandbox.EnsureSimulatorsImage(ctx, have, "bunji-sim:t", find))
	require.Len(t, have.Calls, 1, "an existing image is not built again")
	assert.Equal(t, []string{"image", "inspect", "bunji-sim:t"}, have.Calls[0].Args)

	missing := &executiontest.Commander{Respond: func(c sandbox.Cmd) (string, error) {
		if c.Args[0] == "image" {
			return "", errors.New("no such image")
		}
		return "", nil
	}}
	err := sandbox.EnsureSimulatorsImage(ctx, missing, "bunji-sim:t", find)
	require.ErrorContains(t, err, "bunji-sim was not found")
	require.Len(t, missing.Calls, 1)

	bin := t.TempDir() + "/bunji-sim"
	require.NoError(t, writeFile(bin, "binary"))
	found := func() (string, error) { return bin, nil }
	require.NoError(t, sandbox.EnsureSimulatorsImage(ctx, missing, "bunji-sim:t", found))
	build := missing.Calls[len(missing.Calls)-1]
	assert.Equal(t, "build", build.Args[0])
	assert.Contains(t, build.Args, "bunji-sim:t")
}
