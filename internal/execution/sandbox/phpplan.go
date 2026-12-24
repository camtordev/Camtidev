package sandbox

import (
	"fmt"
	"os"
	"regexp"
	"strings"
)

// phpPackage in RAILPACK_PACKAGES chooses the version of PHP, that is, its image.
const phpPackage = "php@"

// misePHP matches the line of PHP in the tools that the plan installs, as the text of a JSON string has it.
var misePHP = regexp.MustCompile(`\\n\s*php = \\"[^"\\]*\\"`)

// phpFromImage removes PHP from the tools that a plan installs. The version of PHP can only be chosen as one more
// package, and then Railpack also compiles it, with the image that already has it: the compilation fails and nothing
// would use its result.
func phpFromImage(plan string, env map[string]string) error {
	if !strings.Contains(env["RAILPACK_PACKAGES"], phpPackage) {
		return nil
	}
	data, err := os.ReadFile(plan)
	if err != nil {
		return fmt.Errorf("sandbox: read the build plan: %w", err)
	}
	if err := os.WriteFile(plan, misePHP.ReplaceAll(data, nil), 0o600); err != nil {
		return fmt.Errorf("sandbox: write the build plan: %w", err)
	}
	return nil
}
