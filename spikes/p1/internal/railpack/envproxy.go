package railpack

import (
	"encoding/json"
	"fmt"
	"os"
)

// BuildEnv is an opt-in workaround for hosts whose outbound traffic goes through a TLS-inspecting
// proxy (such as the cloud session where P1 runs). It is NOT a product behavior: it only lets
// build steps reach package registries. The project source is never touched.
type BuildEnv struct {
	// CABundle is a PEM file with the system CAs plus the proxy CA.
	CABundle string
	// Proxy is the HTTPS proxy URL reachable from build containers (e.g. on the Docker bridge).
	Proxy   string
	NoProxy string
}

// aptToHTTPS rewrites Debian and Ubuntu mirrors to HTTPS, since the proxy only tunnels HTTPS.
const aptToHTTPS = "sh -c 'for f in /etc/apt/sources.list /etc/apt/sources.list.d/*; do " +
	"[ -f \"$f\" ] && sed -i -e s#http://deb.debian.org#https://deb.debian.org#g " +
	"-e s#http://archive.ubuntu.com#https://archive.ubuntu.com#g " +
	"-e s#http://security.ubuntu.com#https://security.ubuntu.com#g \"$f\"; done; true'"

const (
	caAsset   = "camtidev-build-ca"
	caPath    = "/etc/ssl/certs/ca-certificates.crt"
	stepsKey  = "steps"
	assetsKey = "assets"
)

// Enabled reports whether the workaround is configured.
func (e BuildEnv) Enabled() bool { return e.CABundle != "" || e.Proxy != "" }

// patchPlan injects the CA bundle and proxy variables into every build step of a Railpack plan.
// Steps based on an image get the bundle written over the system bundle before their commands.
func (e BuildEnv) patchPlan(planPath string) error {
	data, err := os.ReadFile(planPath)
	if err != nil {
		return fmt.Errorf("read plan: %w", err)
	}
	var plan map[string]any
	if err := json.Unmarshal(data, &plan); err != nil {
		return fmt.Errorf("parse plan: %w", err)
	}
	ca := ""
	if e.CABundle != "" {
		raw, err := os.ReadFile(e.CABundle)
		if err != nil {
			return fmt.Errorf("read CA bundle: %w", err)
		}
		ca = string(raw)
	}
	steps, _ := plan[stepsKey].([]any)
	for _, s := range steps {
		step, ok := s.(map[string]any)
		if !ok {
			continue
		}
		e.patchStep(step, ca)
	}
	out, err := json.MarshalIndent(plan, "", "  ")
	if err != nil {
		return fmt.Errorf("encode plan: %w", err)
	}
	return os.WriteFile(planPath, out, 0o644)
}

func (e BuildEnv) patchStep(step map[string]any, ca string) {
	vars, _ := step["variables"].(map[string]any)
	if vars == nil {
		vars = map[string]any{}
	}
	if e.Proxy != "" {
		for _, k := range []string{"HTTPS_PROXY", "https_proxy"} { // the session proxy only tunnels HTTPS
			vars[k] = e.Proxy
		}
		vars["NO_PROXY"] = e.NoProxy
		vars["no_proxy"] = e.NoProxy
	}
	if ca != "" {
		for _, k := range []string{"SSL_CERT_FILE", "NODE_EXTRA_CA_CERTS", "REQUESTS_CA_BUNDLE", "PIP_CERT",
			"CURL_CA_BUNDLE", "GIT_SSL_CAINFO"} {
			vars[k] = caPath
		}
	}
	step["variables"] = vars
	if ca == "" || !fromImage(step) {
		return
	}
	assets, _ := step[assetsKey].(map[string]any)
	if assets == nil {
		assets = map[string]any{}
	}
	assets[caAsset] = ca
	step[assetsKey] = assets
	cmds, _ := step["commands"].([]any)
	write := map[string]any{"name": caAsset, "path": caPath, "customName": "install build CA (P1 host workaround)"}
	aptHTTPS := map[string]any{"cmd": aptToHTTPS, "customName": "use HTTPS apt mirrors (P1 host workaround)"}
	step["commands"] = append([]any{write, aptHTTPS}, cmds...)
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
