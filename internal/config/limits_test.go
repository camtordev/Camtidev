package config_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/camtordev/bunji/internal/config"
)

// The container limits of HU-EJE-09 fall back to the defaults and keep what config.yml sets.
func TestContainerLimitsDefaultsAndOverrides(t *testing.T) {
	mem, cpus, pids := config.Config{}.ContainerLimits()
	assert.Equal(t, config.DefaultMemoryMB, mem)
	assert.Equal(t, config.DefaultCPUs, cpus)
	assert.Equal(t, config.DefaultPIDs, pids)

	c := config.Config{Limits: config.Limits{MemoryMB: 512, CPUs: 0.5, PIDs: 64}}
	mem, cpus, pids = c.ContainerLimits()
	assert.Equal(t, 512, mem)
	assert.Equal(t, 0.5, cpus)
	assert.Equal(t, 64, pids)
}
