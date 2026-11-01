package archtest

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
)

// LoadGraph lists the packages of the module rooted at root with `go list`,
// using the given comma-separated build tags (empty for the default set).
//
// Packages with errors are still listed (-e), so a package that does not
// compile yet does not hide the imports of the others. The command runs with
// GOPROXY=off and GOWORK=off: it never reaches the network and never leaves
// the module.
func LoadGraph(ctx context.Context, root, tags string) (Graph, error) {
	module, err := ModulePath(root)
	if err != nil {
		return Graph{}, err
	}
	args := []string{"list", "-e", "-json=ImportPath,Imports,Deps"}
	if tags != "" {
		args = append(args, "-tags", tags)
	}
	args = append(args, "./...")
	cmd := exec.CommandContext(ctx, "go", args...)
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "GOPROXY=off", "GOWORK=off")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return Graph{}, fmt.Errorf("archtest: go list (tags %q): %w: %s", tags, err, stderr.String())
	}
	packages, err := decodePackages(out)
	if err != nil {
		return Graph{}, err
	}
	return Graph{Module: module, Packages: packages}, nil
}

// decodePackages decodes the stream of JSON objects printed by `go list -json`.
func decodePackages(data []byte) ([]Package, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	var packages []Package
	for {
		var p Package
		err := dec.Decode(&p)
		if errors.Is(err, io.EOF) {
			return packages, nil
		}
		if err != nil {
			return nil, fmt.Errorf("archtest: decode go list output: %w", err)
		}
		packages = append(packages, p)
	}
}
