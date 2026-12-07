package sandbox

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// safeOrigin accepts an http(s) origin without characters that could break out of the shell command.
var safeOrigin = regexp.MustCompile(`^https?://[^'\s\\]+$`)

// stripOrigins builds a derived image, with the same tag, in which the origins are removed from the compiled
// files of the application (HU-EJE-08): the frontend then calls its API on the origin that served it.
func (b Builder) stripOrigins(ctx context.Context, log *strings.Builder, req BuildRequest) error {
	var script strings.Builder
	for _, origin := range req.StripOrigins {
		if !safeOrigin.MatchString(origin) {
			return fmt.Errorf("%w: unsafe origin %q", ErrBuild, origin)
		}
		escaped := strings.ReplaceAll(regexp.QuoteMeta(origin), "|", `\|`)
		fmt.Fprintf(&script, " -e 's|%s||g'", escaped)
	}
	dir := filepath.Join(req.WorkDir, "strip-origins")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return fmt.Errorf("sandbox: strip dir: %w", err)
	}
	dockerfile := fmt.Sprintf("FROM %s\nRUN find /app -type f \\( -name '*.js' -o -name '*.mjs' -o -name '*.html' "+
		"-o -name '*.css' \\) -not -path '*/node_modules/*' -exec sed -i%s {} +\n", req.Image, script.String())
	if err := os.WriteFile(filepath.Join(dir, "Dockerfile"), []byte(dockerfile), 0o600); err != nil {
		return fmt.Errorf("sandbox: write Dockerfile: %w", err)
	}
	return b.step(ctx, log, Cmd{Name: "docker", Args: []string{"build", "-t", req.Image, dir}}, ErrBuild)
}
