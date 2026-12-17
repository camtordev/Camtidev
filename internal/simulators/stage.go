package simulators

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/camtordev/bunji/internal/pipeline"
	"github.com/camtordev/bunji/internal/simulators/ca"
)

// Names of the stage and its artifacts.
const (
	// StageName is the stage that prepares the authority of the simulators, before the execution.
	StageName = "simulators"
	// CADirName is the folder with the authority of the project; the simulators container reads it.
	CADirName = "ca"
	// TrustDirName is the folder with what the components of the system mount to trust the authority.
	TrustDirName = "trust"
)

// CAArtifact is simulators/ca.
func CAArtifact() pipeline.ArtifactRef {
	return pipeline.ArtifactRef{Stage: StageName, Name: CADirName, FormatVersion: 1}
}

// TrustArtifact is simulators/trust.
func TrustArtifact() pipeline.ArtifactRef {
	return pipeline.ArtifactRef{Stage: StageName, Name: TrustDirName, FormatVersion: 1}
}

// Stage creates the authority of the project and the files the containers mount to trust it (HU-SIM-01). It never
// installs anything on the machine of the dev: the files stay in the workspace.
type Stage struct{ now func() time.Time }

var _ pipeline.Stage = (*Stage)(nil)

// NewStage returns the stage; now stamps the certificate and defaults to the system clock.
func NewStage(now func() time.Time) *Stage {
	if now == nil {
		now = time.Now
	}
	return &Stage{now: now}
}

// Name returns StageName.
func (s *Stage) Name() string { return StageName }

// Inputs is empty: the authority does not depend on the code.
func (s *Stage) Inputs() []pipeline.ArtifactRef { return nil }

// Outputs are the authority and the trust files.
func (s *Stage) Outputs() []pipeline.ArtifactRef {
	return []pipeline.ArtifactRef{CAArtifact(), TrustArtifact()}
}

// Run generates the authority and writes the certificate, readable by any user of the containers, and the PHP ini.
func (s *Stage) Run(_ context.Context, env pipeline.StageEnv) error {
	authority, err := ca.Generate(env.OutputPath(CADirName), s.now)
	if err != nil {
		return fmt.Errorf("simulators: %w", err)
	}
	trust := env.OutputPath(TrustDirName)
	// Only public files go here and the processes of the containers run as other users, so the folder is open.
	if err := os.MkdirAll(trust, 0o755); err != nil {
		return fmt.Errorf("simulators: %w", err)
	}
	// Only the public certificate is shared; processes of the containers run as other users.
	if err := os.WriteFile(filepath.Join(trust, ca.CertFile), authority.CertPEM(), 0o644); err != nil {
		return fmt.Errorf("simulators: write certificate: %w", err)
	}
	if err := os.Chmod(trust, 0o755); err != nil { // MkdirAll honors the umask
		return fmt.Errorf("simulators: %w", err)
	}
	php := ca.TrustFor("php")
	for target, content := range php.Files {
		if err := os.WriteFile(filepath.Join(trust, filepath.Base(target)), content, 0o644); err != nil {
			return fmt.Errorf("simulators: write %s: %w", filepath.Base(target), err)
		}
	}
	return nil
}
