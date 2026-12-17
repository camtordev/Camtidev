package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func env(m map[string]string) func(string) (string, bool) {
	return func(k string) (string, bool) { v, ok := m[k]; return v, ok }
}

func TestOptionsFromTheEnvironment(t *testing.T) {
	opts, err := optionsFrom(env(map[string]string{envProxyIP: "10.77.3.2"}))
	require.NoError(t, err)
	assert.Equal(t, "10.77.3.2", opts.ProxyIP.String())
	assert.Equal(t, defaultDir, opts.Dir)
	assert.Equal(t, defaultUpstream, opts.Upstream)
	assert.NotNil(t, opts.Catalog.ForHost("api.stripe.com"), "the embedded catalog is loaded")
	assert.Contains(t, opts.Components, "oidc")

	opts, err = optionsFrom(env(map[string]string{envProxyIP: "10.0.0.2", envDir: "/data", envUpstream: "1.1.1.1:53"}))
	require.NoError(t, err)
	assert.Equal(t, "/data", opts.Dir)
	assert.Equal(t, "1.1.1.1:53", opts.Upstream)
}

func TestOptionsNeedTheContainerAddress(t *testing.T) {
	for name, m := range map[string]map[string]string{"missing": {}, "not an ip": {envProxyIP: "sim"}} {
		t.Run(name, func(t *testing.T) {
			_, err := optionsFrom(env(m))
			assert.ErrorContains(t, err, envProxyIP)
		})
	}
}
