package sandbox_test

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v3"

	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

type composeOut struct {
	Services map[string]struct {
		Networks  map[string]any    `yaml:"networks"`
		Ports     []string          `yaml:"ports"`
		DNS       []string          `yaml:"dns"`
		MemLimit  string            `yaml:"mem_limit"`
		CPUs      float64           `yaml:"cpus"`
		PidsLimit int               `yaml:"pids_limit"`
		Labels    map[string]string `yaml:"labels"`
	} `yaml:"services"`
	Networks map[string]struct {
		Internal bool              `yaml:"internal"`
		Labels   map[string]string `yaml:"labels"`
	} `yaml:"networks"`
}

func renderIso(t *testing.T, iso *sandbox.Isolation) composeOut {
	t.Helper()
	rc := sandbox.WithEntryGateway(railpackRecipe())
	data, err := sandbox.RenderIsolated("bunji-proj", "run-1", rc, map[string]map[string]string{"app": {"A": "1"}}, iso)
	require.NoError(t, err)
	var out composeOut
	require.NoError(t, yaml.Unmarshal(data, &out))
	return out
}

// T-EJE-09.1 (U): every service is on the internal network only, except the entry point (the gateway), which is
// the only one that publishes a port, and only on the loopback.
func TestEJE09_1_OnlyTheEntryPointHasARouteOutAndPublishesAPort(t *testing.T) {
	out := renderIso(t, &sandbox.Isolation{})
	assert.True(t, out.Networks["sandbox"].Internal)
	assert.False(t, out.Networks["edge"].Internal)
	for name, svc := range out.Services {
		assert.Contains(t, svc.Networks, "sandbox", name)
		if name == "gateway" {
			assert.Contains(t, svc.Networks, "edge")
			require.Len(t, svc.Ports, 1)
			assert.True(t, strings.HasPrefix(svc.Ports[0], "127.0.0.1::"), svc.Ports[0])
			continue
		}
		assert.NotContains(t, svc.Networks, "edge", name)
		assert.Empty(t, svc.Ports, name)
	}
}

// T-EJE-09.2 (U): the limits reach every container; T-EJE-09.3 (U): networks carry the run label too.
func TestEJE09_2_LimitsAndLabelsOnEverything(t *testing.T) {
	out := renderIso(t, &sandbox.Isolation{Limits: sandbox.Limits{MemoryMB: 512, CPUs: 1.5, PIDs: 256}})
	for name, svc := range out.Services {
		assert.Equal(t, "512m", svc.MemLimit, name)
		assert.Equal(t, 1.5, svc.CPUs, name)
		assert.Equal(t, 256, svc.PidsLimit, name)
		assert.Equal(t, "run-1", svc.Labels[sandbox.RunLabel], name)
	}
	for name, n := range out.Networks {
		assert.Equal(t, "run-1", n.Labels[sandbox.RunLabel], name)
	}
}

func TestSimulatorsContainerIsOnBothNetworksAndIsTheDNS(t *testing.T) {
	out := renderIso(t, &sandbox.Isolation{Simulators: &sandbox.SimulatorsService{Image: "bunji/sim@sha256:x"}})
	sim := out.Services[sandbox.SimulatorsName]
	assert.Contains(t, sim.Networks, "sandbox")
	assert.Contains(t, sim.Networks, "edge")
	for name, svc := range out.Services {
		if name != sandbox.SimulatorsName {
			require.Len(t, svc.DNS, 1, name)
			assert.Regexp(t, `^10\.77\.\d+\.2$`, svc.DNS[0])
		}
	}
}

func TestIsolationNeedsAnEntryPoint(t *testing.T) {
	_, err := sandbox.RenderIsolated("p", "r", railpackRecipe(), nil, &sandbox.Isolation{})
	assert.ErrorIs(t, err, sandbox.ErrNoEntry)
	plain, err := sandbox.RenderRecipe("p", "r", sandbox.WithEntryGateway(railpackRecipe()), nil)
	require.NoError(t, err)
	assert.NotContains(t, string(plain), "internal:", "without isolation nothing changes")
}

func TestWithEntryGatewayPutsTheGatewayInFrontOfTheWebComponent(t *testing.T) {
	rc := sandbox.WithEntryGateway(railpackRecipe())
	require.NotNil(t, rc.Gateway)
	assert.Equal(t, "app", rc.Gateway.Default)
	assert.Equal(t, recipe.GatewayName, rc.WebName())
	again := sandbox.WithEntryGateway(rc)
	assert.Same(t, rc.Gateway, again.Gateway, "an existing gateway is kept")
}

type scripted struct {
	calls []string
	out   map[string]string
}

func (s *scripted) Run(_ context.Context, c sandbox.Cmd) (string, error) {
	line := strings.Join(c.Args, " ")
	s.calls = append(s.calls, line)
	for prefix, out := range s.out {
		if strings.HasPrefix(line, prefix) {
			return out, nil
		}
	}
	return "", nil
}

// T-EJE-09.3 (U): the sweep removes containers, networks and volumes of the runs nobody owns, and only those.
func TestEJE09_3_SweepRemovesWhatNobodyOwns(t *testing.T) {
	cmd := &scripted{out: map[string]string{
		"ps -a --filter label=bunji.run --format":           "bunji-live\nbunji-dead\nbunji-dead\n",
		"ps -aq --filter label=bunji.run=bunji-dead":        "c1\nc2\n",
		"network ls -q --filter label=bunji.run=bunji-dead": "n1\n",
		"volume ls -q --filter label=bunji.run=bunji-dead":  "",
	}}

	cleaned, err := sandbox.Sweep(context.Background(), cmd, func(id string) bool { return id == "bunji-live" })

	require.NoError(t, err)
	assert.Equal(t, []string{"bunji-dead"}, cleaned)
	all := strings.Join(cmd.calls, "\n")
	assert.Contains(t, all, "rm -f -v c1 c2")
	assert.Contains(t, all, "network rm n1")
	assert.NotContains(t, all, "volume rm")
	assert.NotContains(t, all, "bunji-live ")
}
