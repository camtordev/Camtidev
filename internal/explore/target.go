package explore

import (
	"cmp"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"

	"github.com/camtordev/bunji/internal/execution"
	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
	"github.com/camtordev/bunji/internal/pipeline"
	"github.com/camtordev/bunji/internal/simulators/catalog"
	"github.com/camtordev/bunji/simulators"
)

// TargetOf returns where the browser finds the system: the host URL, the network of its
// sandbox (the default one of its compose project unless it is isolated) and the web service by name with its
// container port.
func TargetOf(sys *execution.System, rc recipe.Recipe) Target {
	port := 0
	if rc.Compose != nil {
		port = rc.Compose.Port
	} else if rc.Gateway != nil && sys.Web == recipe.GatewayName {
		port = rc.Gateway.Port
	} else if c, ok := rc.Component(sys.Web); ok {
		port = c.Port
	}
	network := sys.Network
	if network == "" {
		network = sys.Project + "_default"
	}
	t := Target{HostURL: sys.URL, Network: network}
	if sys.Network != "" { // the closed network cannot publish the DevTools port of the browser
		t.Entry = sys.Project + "_" + sandbox.NetworkEdge
		// A closed sandbox always has its entry point, the gateway, on the entry network too (D-18).
		t.Proxy = "http://" + recipe.GatewayName + ":" + strconv.Itoa(sandbox.GatewayPort)
	}
	if port > 0 {
		t.InternalURL = "http://" + sys.Web + ":" + strconv.Itoa(port)
	}
	return t
}

// simulatedProviders completes t with the hosts of the login providers that the sandbox simulates and the key of the
// authority that signs them. Without the authority, a closed network or the login simulator, t stays as it is.
func (s *Stage) simulatedProviders(env pipeline.StageEnv, sys *execution.System, rc recipe.Recipe, t *Target) error {
	simulated := slices.ContainsFunc(rc.Services, func(v recipe.Service) bool { return v.Name == sandbox.OIDCService })
	if s.opts.Authority.Name == "" || t.Proxy == "" || !simulated {
		return nil
	}
	data, err := os.ReadFile(filepath.Join(env.InputPath(s.opts.Authority), sandbox.TrustCAFile))
	if err != nil {
		return fmt.Errorf("explore: read the authority of the simulators: %w", err)
	}
	if t.AuthorityKey, err = publicKeyHash(data); err != nil {
		return err
	}
	cat, err := catalog.Load(simulators.FS)
	if err != nil {
		return fmt.Errorf("explore: %w", err)
	}
	t.Hosts = map[string]string{}
	for _, sim := range cat.All() {
		if slices.ContainsFunc(sim.Routes, func(r catalog.Route) bool {
			return r.Forward != nil && r.Forward.To == sandbox.OIDCService
		}) {
			for _, h := range sim.Hosts {
				t.Hosts[h] = cmp.Or(sys.SimulatorsIP, sandbox.SimulatorsAddress(sys.Project, 0))
			}
		}
	}
	return nil
}

// errAuthority is a file that holds no certificate.
var errAuthority = errors.New("explore: the authority of the simulators has no certificate")

// publicKeyHash returns the SHA-256, in base64, of the public key of a certificate in PEM.
func publicKeyHash(data []byte) (string, error) {
	block, _ := pem.Decode(data)
	if block == nil {
		return "", errAuthority
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return "", fmt.Errorf("%w: %w", errAuthority, err)
	}
	sum := sha256.Sum256(cert.RawSubjectPublicKeyInfo)
	return base64.StdEncoding.EncodeToString(sum[:]), nil
}
