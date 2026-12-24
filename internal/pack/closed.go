package pack

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
	"github.com/camtordev/bunji/internal/simulators/ca"
)

const (
	// simulatorsDir is the folder of the package with the authority of its simulators.
	simulatorsDir = FilesDir + "/simulators"
	// simulatorsMount is where the simulators keep their folder inside the container.
	simulatorsMount = "/sim"
	// authorityYears is how long the authority of a package lasts: a replica stays up much longer than a run.
	authorityYears = 10
	// runSubnet and packageSubnet start the addresses of the closed network. A package has its own, so that it can be
	// deployed on the machine where the sandbox of the run is still up.
	runSubnet     = "10.77."
	packageSubnet = "10.78."
)

// closeSystem prepares the compose of an isolated run for its package (HU-EMP-01): the simulators go with an authority
// of their own, made here, so the key of the run never leaves the machine of the dev, and the closed network gets
// other addresses. It returns the compose and the files that stand for the mounts of the run, by their source; a run
// without simulators comes back as it is.
func closeSystem(system []byte, out string, now func() time.Time) ([]byte, map[string]string, error) {
	var doc map[string]any
	if err := yaml.Unmarshal(system, &doc); err != nil {
		return nil, nil, fmt.Errorf("%w: %w", ErrCompose, err)
	}
	services, _ := doc["services"].(map[string]any)
	sim, ok := services[sandbox.SimulatorsName].(map[string]any)
	if !ok {
		return system, nil, nil
	}
	if err := writeAuthority(filepath.Join(out, filepath.FromSlash(simulatorsDir)), now); err != nil {
		return nil, nil, err
	}
	const authority = "./authority"
	files := map[string]string{authority: simulatorsDir + "/ca"}
	sim["volumes"] = []any{authority + ":" + simulatorsMount + "/ca:ro"}
	for _, svc := range services {
		if m, ok := svc.(map[string]any); ok {
			trustPackage(asList(m["volumes"]), files)
		}
	}
	moved, _ := move(doc).(map[string]any)
	closed, err := yaml.Marshal(moved)
	if err != nil {
		return nil, nil, fmt.Errorf("pack: encode compose: %w", err)
	}
	return closed, files, nil
}

// trustPackage points the mounts of the certificate and of the PHP settings, known by where the container sees them,
// to the files of the package. Any other mount stays, and Render refuses the ones that are not in the package.
func trustPackage(volumes []any, files map[string]string) {
	for i, v := range volumes {
		_, target, _ := strings.Cut(fmt.Sprint(v), ":")
		switch path := strings.TrimSuffix(target, ":ro"); path {
		case ca.ContainerCAPath, ca.PHPIniPath:
			name := filepath.Base(path)
			volumes[i] = "./trust/" + name + ":" + path + ":ro"
			files["./trust/"+name] = simulatorsDir + "/trust/" + name
		}
	}
}

func writeAuthority(dir string, now func() time.Time) error {
	authority, err := ca.GenerateFor(filepath.Join(dir, "ca"), authorityYears*365*24*time.Hour, now)
	if err != nil {
		return fmt.Errorf("pack: authority of the simulators: %w", err)
	}
	trust := filepath.Join(dir, "trust")
	files := map[string][]byte{filepath.Base(ca.ContainerCAPath): authority.CertPEM()}
	for target, content := range ca.TrustFor("php").Files {
		files[filepath.Base(target)] = content
	}
	for name, content := range files {
		if err := writeFile(filepath.Join(trust, name), content); err != nil {
			return err
		}
		// Only public files: the processes of the containers run as other users.
		if err := os.Chmod(filepath.Join(trust, name), sharedFileMode); err != nil {
			return fmt.Errorf("pack: %w", err)
		}
	}
	return share(trust, sharedDirMode)
}

// move changes the addresses of the closed network in every value of a compose document.
func move(v any) any {
	switch x := v.(type) {
	case map[string]any:
		for k := range x {
			x[k] = move(x[k])
		}
	case []any:
		for i := range x {
			x[i] = move(x[i])
		}
	case string:
		if strings.HasPrefix(x, runSubnet) {
			return packageSubnet + strings.TrimPrefix(x, runSubnet)
		}
	}
	return v
}

// withoutGateway removes the gateway of a system whose sessions talk to the application itself: each link has its own
// container, which the gateway does not know.
func withoutGateway(system []byte) ([]byte, error) {
	var doc map[string]any
	if err := yaml.Unmarshal(system, &doc); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrCompose, err)
	}
	services, _ := doc["services"].(map[string]any)
	delete(services, recipe.GatewayName)
	out, err := yaml.Marshal(doc)
	if err != nil {
		return nil, fmt.Errorf("pack: encode compose: %w", err)
	}
	return out, nil
}
