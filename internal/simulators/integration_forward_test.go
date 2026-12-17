//go:build integration

package simulators_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/execution/sandbox"
	"github.com/camtordev/bunji/internal/pipeline"
	"github.com/camtordev/bunji/internal/simulators"
)

// T-SIM-02.1 and T-SIM-05.5 in a real sandbox network: the sign in with Google of the project reaches the login
// provider simulator and a bucket of Amazon S3 reaches the local storage, both through the simulators container, with
// the services declared the way the cascade declares them.
func TestSIM02_05_ProviderAndStorageAreReachedThroughTheSimulators(t *testing.T) {
	const ip = "10.77.202.2"
	curl := startForwardSandbox(t, ip)
	var body string
	var err error
	for i := 0; i < 30; i++ { // the Java servers take a while to start
		if body, err = curl("https://accounts.google.com/.well-known/openid-configuration"); err == nil &&
			strings.Contains(body, "authorization_endpoint") {
			break
		}
		time.Sleep(2 * time.Second)
	}
	require.NoError(t, err, body)
	assert.Contains(t, body, "authorization_endpoint", "the login provider answers as Google")

	url := "https://" + sandbox.S3Bucket + ".s3.amazonaws.com/hello.txt"
	var out string
	for i := 0; i < 30; i++ {
		if out, err = curl("-X", "PUT", "-d", "hola s3", "-w", "%{http_code}", "-o", "/dev/null", url); err == nil &&
			out == "200" {
			break
		}
		time.Sleep(2 * time.Second)
	}
	require.NoError(t, err, out)
	assert.Equal(t, "200", out)
	body, err = curl(url)
	require.NoError(t, err, body)
	assert.Equal(t, "hola s3", body, "the object is read back from the local storage")
}

// startForwardSandbox starts the simulators, the login provider and the storage in an internal network and returns
// a function that runs curl inside that network, trusting the CA of the project and resolving through the simulators.
func startForwardSandbox(t *testing.T, ip string) func(args ...string) (string, error) {
	t.Helper()
	const network = "bunji-sim-fwd"
	image := "bunji-sim:itest-fwd"
	bin := buildSim(t)
	require.NoError(t, sandbox.EnsureSimulatorsImage(t.Context(), sandbox.ExecCommander{}, image,
		func() (string, error) { return bin, nil }))
	t.Cleanup(func() { _ = exec.Command("docker", "rmi", "-f", image).Run() })
	dir := t.TempDir()
	require.NoError(t, simulators.NewStage(nil).Run(t.Context(), pipeline.StageEnv{Dir: dir}))
	require.NoError(t, os.Chmod(dir, 0o777))

	_ = exec.Command("docker", "network", "rm", network).Run()
	docker(t, "network", "create", "--internal", "--subnet", "10.77.202.0/24", network)
	t.Cleanup(func() { _ = exec.Command("docker", "network", "rm", network).Run() })
	run := func(args ...string) {
		id := docker(t, append([]string{"run", "-d", "--rm", "--network", network}, args...)...)
		t.Cleanup(func() { _ = exec.Command("docker", "rm", "-f", id).Run() })
	}
	run("--ip", ip, "-v", dir+":/sim", "-e", "BUNJI_SIM_PROXY_IP="+ip, image)
	oidc, s3 := sandbox.OIDCSimulator(), sandbox.S3Storage()
	run("--network-alias", "oidc", "-e", "JSON_CONFIG="+oidc.Env["JSON_CONFIG"], oidc.Image)
	run("--network-alias", "s3", "-e", "COM_ADOBE_TESTING_S3MOCK_STORE_INITIAL_BUCKETS="+sandbox.S3Bucket, s3.Image)

	curl := func(args ...string) (string, error) {
		a := append([]string{"run", "--rm", "--network", network, "--dns", ip,
			"-v", filepath.Join(dir, "trust") + ":/etc/bunji:ro", "curlimages/curl:8.11.1", "-s", "--max-time", "10",
			"--cacert", "/etc/bunji/ca.pem"}, args...)
		out, err := exec.Command("docker", a...).CombinedOutput()
		return string(out), err
	}
	return curl
}
