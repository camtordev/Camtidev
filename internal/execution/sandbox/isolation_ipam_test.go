package sandbox_test

import (
	"net"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v3"

	"github.com/camtordev/bunji/internal/execution/sandbox"
)

// HU-EJE-09 with simulators: the fixed address of the simulators is outside the range Docker hands out to the other
// services. Before, a database that started first could take it, and the simulators failed with "Address already in
// use" (seen with microblog on 2026-12-23).
func TestEJE09_SimulatorsAddressIsOutsideTheDynamicRange(t *testing.T) {
	rc := sandbox.WithEntryGateway(railpackRecipe())
	data, err := sandbox.RenderIsolated("bunji-proj", "run-1", rc, nil,
		&sandbox.Isolation{Simulators: &sandbox.SimulatorsService{Image: "bunji/sim@sha256:x"}})
	require.NoError(t, err)
	var out struct {
		Networks map[string]struct {
			IPAM struct {
				Config []map[string]string `yaml:"config"`
			} `yaml:"ipam"`
		} `yaml:"networks"`
		Services map[string]struct {
			Networks map[string]*struct {
				IPv4 string `yaml:"ipv4_address"`
			} `yaml:"networks"`
		} `yaml:"services"`
	}
	require.NoError(t, yaml.Unmarshal(data, &out))
	cfg := out.Networks["sandbox"].IPAM.Config
	require.Len(t, cfg, 1)
	_, subnet, err := net.ParseCIDR(cfg[0]["subnet"])
	require.NoError(t, err)
	_, dynamic, err := net.ParseCIDR(cfg[0]["ip_range"])
	require.NoError(t, err, "the dynamic range is set")
	assert.True(t, subnet.Contains(dynamic.IP))
	fixed := net.ParseIP(out.Services[sandbox.SimulatorsName].Networks["sandbox"].IPv4)
	require.NotNil(t, fixed)
	assert.True(t, subnet.Contains(fixed))
	assert.False(t, dynamic.Contains(fixed), "the fixed address is never handed out to another service")
}
