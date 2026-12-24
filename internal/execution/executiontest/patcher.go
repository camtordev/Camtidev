package executiontest

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/camtordev/bunji/internal/execution/sandbox"
)

// Environment variables that enable the build workaround in integration tests. They are set only in
// sessions whose outbound traffic goes through a TLS-inspecting HTTPS proxy; CI leaves them unset.
const (
	// EnvBuildProxy is the HTTPS proxy reachable from build containers.
	EnvBuildProxy = "BUNJI_TEST_BUILD_PROXY"
	// EnvBuildCA is a PEM bundle with the system CAs plus the proxy CA.
	EnvBuildCA = "BUNJI_TEST_BUILD_CA"
)

// aptToHTTPS rewrites Debian and Ubuntu mirrors to HTTPS, since such proxies only tunnel HTTPS.
const aptToHTTPS = "sh -c 'for f in /etc/apt/sources.list /etc/apt/sources.list.d/*; do " +
	"[ -f \"$f\" ] && sed -i -e s#http://deb.debian.org#https://deb.debian.org#g " +
	"-e s#http://archive.ubuntu.com#https://archive.ubuntu.com#g " +
	"-e s#http://security.ubuntu.com#https://security.ubuntu.com#g \"$f\"; done; true'"

const caPath = "/etc/ssl/certs/ca-certificates.crt"

// ProxyPatcher injects a proxy and a CA bundle into every step of a Railpack plan.
type ProxyPatcher struct {
	Proxy    string
	CABundle string
}

// SessionPatcher returns the ProxyPatcher configured by EnvBuildProxy and EnvBuildCA, or nil
// when they are unset (CI and the machine of the dev).
func SessionPatcher() sandbox.PlanPatcher {
	p := ProxyPatcher{Proxy: os.Getenv(EnvBuildProxy), CABundle: os.Getenv(EnvBuildCA)}
	if p.Proxy == "" && p.CABundle == "" {
		return nil
	}
	return p
}

// PatchPlan rewrites the plan at path.
func (p ProxyPatcher) PatchPlan(_ context.Context, path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("executiontest: read plan: %w", err)
	}
	var plan map[string]any
	if err := json.Unmarshal(data, &plan); err != nil {
		return fmt.Errorf("executiontest: parse plan: %w", err)
	}
	ca := ""
	if p.CABundle != "" {
		raw, err := os.ReadFile(p.CABundle)
		if err != nil {
			return fmt.Errorf("executiontest: read CA: %w", err)
		}
		ca = string(raw)
	}
	steps, _ := plan["steps"].([]any)
	for _, s := range steps {
		if step, ok := s.(map[string]any); ok {
			p.patchStep(step, ca)
		}
	}
	out, err := json.MarshalIndent(plan, "", "  ")
	if err != nil {
		return fmt.Errorf("executiontest: encode plan: %w", err)
	}
	if err := os.WriteFile(path, out, 0o600); err != nil {
		return fmt.Errorf("executiontest: write plan: %w", err)
	}
	return nil
}

func (p ProxyPatcher) patchStep(step map[string]any, ca string) {
	vars, _ := step["variables"].(map[string]any)
	if vars == nil {
		vars = map[string]any{}
	}
	if p.Proxy != "" {
		for _, k := range []string{"HTTPS_PROXY", "https_proxy"} {
			vars[k] = p.Proxy
		}
		vars["NO_PROXY"], vars["no_proxy"] = "localhost,127.0.0.1", "localhost,127.0.0.1"
	}
	if ca != "" {
		for _, k := range []string{"SSL_CERT_FILE", "NODE_EXTRA_CA_CERTS", "REQUESTS_CA_BUNDLE", "PIP_CERT",
			"CURL_CA_BUNDLE", "GIT_SSL_CAINFO"} {
			vars[k] = caPath
		}
	}
	step["variables"] = vars
	if ca != "" {
		trustInJava(step)
	}
	if ca == "" || !fromImage(step) {
		return
	}
	assets, _ := step["assets"].(map[string]any)
	if assets == nil {
		assets = map[string]any{}
	}
	assets["bunji-build-ca"] = ca
	step["assets"] = assets
	cmds, _ := step["commands"].([]any)
	write := map[string]any{"name": "bunji-build-ca", "path": caPath, "customName": "install test build CA"}
	https := map[string]any{"cmd": aptToHTTPS, "customName": "use HTTPS apt mirrors"}
	// A step that updates the package ca-certificates writes the bundle again, from this folder too.
	keep := map[string]any{"cmd": "sh -c 'mkdir -p /usr/local/share/ca-certificates && cp " + caPath +
		" /usr/local/share/ca-certificates/bunji-build.crt'", "customName": "keep the test build CA"}
	step["commands"] = append([]any{write, keep, https}, cmds...)
}

func fromImage(step map[string]any) bool {
	inputs, _ := step["inputs"].([]any)
	for _, in := range inputs {
		if m, ok := in.(map[string]any); ok && m["image"] != nil {
			return true
		}
	}
	return false
}

// importCA adds the certificates of the bundle to the trust store of the JDK: Java reads neither the system store nor
// the variables of the other tools.
const importCA = "cd /tmp && csplit -s -z -f ca- " + caPath + ` '/BEGIN CERTIFICATE/' '{*}'
store=$(find -L /mise/installs /usr/lib/jvm -path '*security/cacerts' 2>/dev/null | head -n 1)
for f in ca-*; do
  keytool -importcert -noprompt -keystore "$store" -storepass changeit -alias "$f" -file "$f" 2>/dev/null || true
done
`

// trustInJava runs importCA before the first command of a step that uses Maven or Gradle.
func trustInJava(step map[string]any) {
	cmds, _ := step["commands"].([]any)
	i := slices.IndexFunc(cmds, func(c any) bool {
		m, _ := c.(map[string]any)
		cmd, _ := m["cmd"].(string)
		return strings.Contains(cmd, "mvn") || strings.Contains(cmd, "gradle")
	})
	if i < 0 {
		return
	}
	assets, _ := step["assets"].(map[string]any)
	if assets == nil {
		assets = map[string]any{}
		step["assets"] = assets
	}
	assets["bunji-java-ca"] = importCA
	const script = "/tmp/bunji-java-ca.sh"
	step["commands"] = slices.Insert(slices.Clone(cmds), i,
		any(map[string]any{"name": "bunji-java-ca", "path": script, "customName": "write the Java CA script"}),
		any(map[string]any{"cmd": "sh " + script, "customName": "trust the test build CA in Java"}))
}
