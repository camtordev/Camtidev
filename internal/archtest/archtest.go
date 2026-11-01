package archtest

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Rule identifiers reported in a Finding.
const (
	// RuleReplicaDeps: cmd/camtidev-replica only depends on replica, agent,
	// model, llm, telemetry, config, dbclone, manifest and i18n.
	RuleReplicaDeps = "replica-deps"
	// RuleEEImports: no package outside ee/ imports ee/.
	RuleEEImports = "ee-imports"
	// RuleModelIsolation: model imports no other domain module.
	RuleModelIsolation = "model-isolation"
	// RuleSharedIsolation: dbclone, manifest and i18n import no other domain
	// module, except that manifest may import model.
	RuleSharedIsolation = "shared-isolation"
	// RuleFileLength: .ts, .tsx, .yaml and .yml files have at most MaxFileLines lines.
	RuleFileLength = "file-length"
)

// MaxFileLines is the maximum number of lines per file, counting every line.
const MaxFileLines = 500

var (
	// ErrNoModuleRoot means no go.mod was found in a directory or its parents.
	ErrNoModuleRoot = errors.New("archtest: no go.mod found")
	// ErrNoModulePath means go.mod has no module directive.
	ErrNoModulePath = errors.New("archtest: go.mod has no module directive")
)

// Finding is one violation of an architecture rule.
type Finding struct {
	// Rule is one of the Rule* identifiers.
	Rule string
	// Subject is the package import path or the slash-separated file path.
	Subject string
	// Detail explains the violation.
	Detail string
}

// String renders the finding as "rule: subject: detail".
func (f Finding) String() string {
	return f.Rule + ": " + f.Subject + ": " + f.Detail
}

// ModuleRoot returns the nearest directory, starting at dir and walking up,
// that contains a go.mod file.
func ModuleRoot(dir string) (string, error) {
	current, err := filepath.Abs(dir)
	if err != nil {
		return "", fmt.Errorf("archtest: resolve %s: %w", dir, err)
	}
	for {
		info, statErr := os.Stat(filepath.Join(current, "go.mod"))
		if statErr == nil && !info.IsDir() {
			return current, nil
		}
		parent := filepath.Dir(current)
		if parent == current {
			return "", fmt.Errorf("%w from %s", ErrNoModuleRoot, dir)
		}
		current = parent
	}
}

// ModulePath reads the module path declared in root/go.mod.
func ModulePath(root string) (string, error) {
	data, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		return "", fmt.Errorf("archtest: read go.mod: %w", err)
	}
	scanner := bufio.NewScanner(bytes.NewReader(data))
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) >= 2 && fields[0] == "module" {
			return strings.Trim(fields[1], `"`), nil
		}
	}
	if err := scanner.Err(); err != nil {
		return "", fmt.Errorf("archtest: scan go.mod: %w", err)
	}
	return "", ErrNoModulePath
}
