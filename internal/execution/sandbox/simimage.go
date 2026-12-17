package sandbox

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
)

// SimulatorsBinary is the path of bunji-sim inside its image.
const SimulatorsBinary = "/usr/local/bin/bunji-sim"

// simulatorsDockerfile builds the image of the simulators from the static bunji-sim binary.
const simulatorsDockerfile = `FROM alpine:3.20
COPY bunji-sim ` + SimulatorsBinary + `
ENTRYPOINT ["` + SimulatorsBinary + `"]
`

// EnsureSimulatorsImage returns nil when the image ref exists; otherwise it builds it from the binary that find
// returns, the way bunji package does with the replica.
func EnsureSimulatorsImage(ctx context.Context, cmd Commander, ref string, find func() (string, error)) error {
	if _, err := cmd.Run(ctx, Cmd{Name: "docker", Args: []string{"image", "inspect", ref}}); err == nil {
		return nil
	}
	binary, err := find()
	if err != nil {
		return fmt.Errorf("sandbox: image %s is missing and bunji-sim was not found to build it: %w", ref, err)
	}
	dir, err := os.MkdirTemp("", "bunji-sim-image-")
	if err != nil {
		return fmt.Errorf("sandbox: temporary folder: %w", err)
	}
	defer func() { _ = os.RemoveAll(dir) }()
	data, err := os.ReadFile(binary)
	if err != nil {
		return fmt.Errorf("sandbox: read %s: %w", binary, err)
	}
	if err := os.WriteFile(filepath.Join(dir, "bunji-sim"), data, 0o755); err != nil {
		return fmt.Errorf("sandbox: copy bunji-sim: %w", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "Dockerfile"), []byte(simulatorsDockerfile), 0o600); err != nil {
		return fmt.Errorf("sandbox: write Dockerfile: %w", err)
	}
	if out, err := cmd.Run(ctx, Cmd{Name: "docker", Args: []string{"build", "-q", "-t", ref, dir}}); err != nil {
		return fmt.Errorf("sandbox: build %s: %w: %s", ref, err, out)
	}
	return nil
}
