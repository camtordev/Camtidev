package sandbox

import (
	"fmt"
	"path/filepath"

	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/simulators/ca"
)

// TrustFiles are the files the stage of the simulators leaves in Isolation.TrustDir.
const (
	// TrustCAFile is the certificate of the authority, readable by any user of the containers.
	TrustCAFile = "ca.pem"
	// TrustPHPIni is the ini that makes PHP trust it.
	TrustPHPIni = ca.PHPIniName
)

// trustSimulators makes every component of the system trust the authority of the simulators (CA-SIM-01.2): the
// certificate and, for PHP, its ini are mounted read only, the language variables are set, and for Java the import
// into the trust store runs before the command of the component. Variables the project sets itself are kept.
func trustSimulators(cf *composeFile, rc recipe.Recipe, iso *Isolation) {
	if iso.Simulators == nil || iso.TrustDir == "" {
		return
	}
	for _, c := range rc.Components {
		svc, ok := cf.Services[c.Name]
		if !ok {
			continue
		}
		t := ca.TrustFor(c.Language)
		if svc.Environment == nil {
			svc.Environment = map[string]string{}
		}
		for k, v := range t.Env {
			if _, set := svc.Environment[k]; !set {
				svc.Environment[k] = v
			}
		}
		svc.Volumes = append(svc.Volumes, mount(filepath.Join(iso.TrustDir, TrustCAFile), ca.ContainerCAPath))
		for target := range t.Files {
			svc.Volumes = append(svc.Volumes, mount(filepath.Join(iso.TrustDir, filepath.Base(target)), target))
		}
		if t.PreStart != "" && c.Command != "" {
			svc.Command = []string{"sh", "-c", t.PreStart + " && " + c.Command}
		}
		cf.Services[c.Name] = svc
	}
}

// mount is a read only bind mount of a host file.
func mount(host, container string) string { return fmt.Sprintf("%s:%s:ro", host, container) }
