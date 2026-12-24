package pack_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/pack"
	"github.com/camtordev/bunji/internal/replica"
)

// closedCompose is a run closed with the simulators, as the sandbox renders it: absolute mounts of the workspace.
const closedCompose = `services:
  app:
    image: bunji-app:r1
    environment: {PRICE: "10$$", SSL_CERT_FILE: /etc/bunji/ca.pem}
    volumes: ["/home/dev/.cache/bunji/k/simulators/trust/ca.pem:/etc/bunji/ca.pem:ro"]
    networks: {sandbox: null}
    dns: [10.77.9.2]
  gateway:
    image: caddy:2
    ports: ["127.0.0.1::80"]
    volumes: ["./Caddyfile:/etc/caddy/Caddyfile:ro"]
    networks: {sandbox: null, edge: null}
    depends_on: {app: {condition: service_started}}
  simulators:
    image: bunji-sim:1
    environment: {BUNJI_SIM_DIR: /sim, BUNJI_SIM_PROXY_IP: 10.77.9.2}
    volumes: ["/home/dev/.cache/bunji/k/simulators:/sim"]
    networks: {edge: null, sandbox: {ipv4_address: 10.77.9.2}}
networks:
  edge: {}
  sandbox:
    internal: true
    ipam: {config: [{ip_range: 10.77.9.128/25, subnet: 10.77.9.0/24}]}
`

func closedRun(t *testing.T, sessions bool) pack.Source {
	t.Helper()
	src := writeRun(t)
	require.NoError(t, os.WriteFile(src.ComposeFile, []byte(closedCompose), 0o600))
	src.Database = nil
	if sessions {
		src.Sessions = &pack.Sessions{SocketProxyImage: pack.SocketProxyImage, Web: "app", WebPort: 3000}
	}
	return src
}

// CA-EMP-01.1: the package of a closed run has its simulators with an authority of its own, never the key of the run,
// and addresses that do not collide with the sandbox of the run.
func TestEMP01_1_ClosedRun(t *testing.T) {
	out := filepath.Join(t.TempDir(), "pkg")

	_, err := pack.Package(context.Background(), closedRun(t, false), out, &fakeDocker{})

	require.NoError(t, err)
	compose, err := os.ReadFile(filepath.Join(out, "compose.yml"))
	require.NoError(t, err)
	text := string(compose)
	assert.NotContains(t, text, "/home/dev")
	assert.NotContains(t, text, "10.77.")
	assert.Contains(t, text, "10.78.9.2")
	assert.Contains(t, text, "./files/simulators/ca:/sim/ca:ro")
	assert.Contains(t, text, "./files/simulators/trust/ca.pem:/etc/bunji/ca.pem:ro")
	assert.Contains(t, text, "http://gateway:80")
	signer, err := os.ReadFile(filepath.Join(out, "files/simulators/ca/ca.pem"))
	require.NoError(t, err)
	trusted, err := os.ReadFile(filepath.Join(out, "files/simulators/trust/ca.pem"))
	require.NoError(t, err)
	assert.Equal(t, string(signer), string(trusted))
	assert.FileExists(t, filepath.Join(out, "files/simulators/ca/ca.key"))
}

// CA-REP-01.1: with sessions each link runs the application, not the gateway that stands in front of it, with the
// simulators as its resolver, the certificate in its image and the values as the application had them.
func TestEMP01_1_ClosedRunWithSessions(t *testing.T) {
	out := filepath.Join(t.TempDir(), "pkg")
	d := &hookDocker{}

	_, err := pack.Package(context.Background(), closedRun(t, true), out, d)

	require.NoError(t, err)
	spec, err := replica.ReadSessionSpec(filepath.Join(out, pack.SessionFile))
	require.NoError(t, err)
	assert.Equal(t, derivedImage, spec.Image)
	assert.Equal(t, 3000, spec.Port)
	assert.Equal(t, []string{"10.78.9.2"}, spec.DNS)
	assert.Equal(t, "10$", spec.Env["PRICE"])
	assert.Contains(t, d.files["/etc/bunji/ca.pem"], "CERTIFICATE")
	compose, err := os.ReadFile(filepath.Join(out, "compose.yml"))
	require.NoError(t, err)
	assert.False(t, strings.Contains(string(compose), "gateway:"), "the gateway only knows one application")
}

// CA-EMP-01.1: a mount that the packager does not know stays refused.
func TestEMP01_1_ClosedRunRefusesOtherMounts(t *testing.T) {
	src := closedRun(t, false)
	other := strings.Replace(closedCompose, "/etc/bunji/ca.pem:ro", "/etc/other.pem:ro", 1)
	require.NoError(t, os.WriteFile(src.ComposeFile, []byte(other), 0o600))

	_, err := pack.Package(context.Background(), src, filepath.Join(t.TempDir(), "pkg"), &fakeDocker{})

	assert.ErrorIs(t, err, pack.ErrCompose)
}
