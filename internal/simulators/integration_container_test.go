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

const (
	simNetwork = "bunji-sim-test"
	simIP      = "10.77.201.2"
)

func docker(t *testing.T, args ...string) string {
	t.Helper()
	out, err := exec.Command("docker", args...).CombinedOutput()
	require.NoError(t, err, "docker %s: %s", strings.Join(args, " "), out)
	return strings.TrimSpace(string(out))
}

// buildSim compiles bunji-sim for Linux and returns the path of the binary.
func buildSim(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "bunji-sim")
	cmd := exec.Command("go", "build", "-o", bin, "github.com/camtordev/bunji/cmd/bunji-sim")
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOOS=linux")
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, string(out))
	return bin
}

// T-SIM-01.1 and T-SIM-01.2 in a real sandbox network: a container that only has the internal network and the
// simulators as its DNS reaches an external host over HTTPS, trusting the authority of the project, and gets the
// answer of the simulator; a host with no simulator is answered with the controlled error and logged; and the
// container has no way out.
func TestSIM01_ContainerAnswersExternalHostsInsideTheInternalNetwork(t *testing.T) {
	image := "bunji-sim:itest"
	bin := buildSim(t)
	require.NoError(t, sandbox.EnsureSimulatorsImage(t.Context(), sandbox.ExecCommander{}, image,
		func() (string, error) { return bin, nil }))
	t.Cleanup(func() { _ = exec.Command("docker", "rmi", "-f", image).Run() })

	dir := t.TempDir()
	require.NoError(t, simulators.NewStage(nil).Run(t.Context(), pipeline.StageEnv{Dir: dir}))
	require.NoError(t, os.Chmod(dir, 0o777)) // the container writes log.jsonl as root, the test reads it as itself

	_ = exec.Command("docker", "network", "rm", simNetwork).Run()
	docker(t, "network", "create", "--internal", "--subnet", "10.77.201.0/24", simNetwork)
	t.Cleanup(func() { _ = exec.Command("docker", "network", "rm", simNetwork).Run() })
	id := docker(t, "run", "-d", "--rm", "--network", simNetwork, "--ip", simIP, "-v", dir+":/sim",
		"-e", "BUNJI_SIM_PROXY_IP="+simIP, image)
	t.Cleanup(func() { _ = exec.Command("docker", "rm", "-f", id).Run() })
	time.Sleep(2 * time.Second)

	curl := func(args ...string) (string, error) {
		a := append([]string{"run", "--rm", "--network", simNetwork, "--dns", simIP,
			"-v", filepath.Join(dir, "trust") + ":/etc/bunji:ro", "curlimages/curl:8.11.1", "-s", "--max-time", "10",
			"--cacert", "/etc/bunji/ca.pem"}, args...)
		out, err := exec.Command("docker", a...).CombinedOutput()
		return string(out), err
	}
	body, err := curl("-X", "POST", "-d", "amount=500&source=tok_ok", "https://api.stripe.com/v1/charges")
	require.NoError(t, err, body)
	assert.Contains(t, body, `"status":"succeeded"`)
	assert.Contains(t, body, `"amount":500`)

	body, err = curl("https://no-simulator.example.test/x")
	require.NoError(t, err, body)
	assert.Contains(t, body, "simulator", "the controlled error names what is missing")

	_, err = curl("--connect-timeout", "3", "http://1.1.1.1/")
	assert.Error(t, err, "a container with only the internal network cannot reach the internet")

	log, err := os.ReadFile(filepath.Join(dir, simulators.LogFile))
	require.NoError(t, err)
	assert.Contains(t, string(log), "api.stripe.com")
	assert.Contains(t, string(log), "no-simulator.example.test")
	assert.Contains(t, string(log), "sin simulador")
}
