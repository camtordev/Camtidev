package model

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Resources are the places evidence points to.
type Resources struct {
	// SourceDir is the isolated copy of the source: code, OpenAPI and LLM evidence.
	SourceDir string
	// EvidenceDir holds screenshots/, network/ and the introspection outputs.
	EvidenceDir string
	// Index has the screenshot hashes (D-06).
	Index EvidenceIndex
}

// VerifyEvidence checks that every evidence of m points to an existing resource (CA-MOD-02.2):
// "path:line" inside the source copy (or the evidence folder for introspection) with that line,
// a screenshot of a state of the model listed in the index with its hash, or a network record.
// Hashes are checked when present. It returns ErrUnresolvedEvidence listing each failure.
func VerifyEvidence(ctx context.Context, m *Model, res Resources) error {
	states := map[string]bool{}
	for _, s := range m.States {
		states[s.ID] = true
	}
	var problems []string
	for _, ev := range m.Evidence {
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("model: verify evidence: %w", err)
		}
		if err := verifyOne(ev, res, states); err != nil {
			problems = append(problems, fmt.Sprintf("%s (%s %s): %v", ev.ID, ev.Kind, ev.Ref, err))
		}
	}
	if len(problems) > 0 {
		return fmt.Errorf("%w: %s", ErrUnresolvedEvidence, strings.Join(problems, "; "))
	}
	return nil
}

func verifyOne(ev Evidence, res Resources, states map[string]bool) error {
	switch ev.Kind {
	case EvidenceCode, EvidenceOpenAPI, EvidenceLLM:
		return verifyLine(res.SourceDir, ev)
	case EvidenceIntrospection:
		return verifyLine(res.EvidenceDir, ev)
	case EvidenceNetwork:
		return verifyFile(filepath.Join(res.EvidenceDir, "network", ev.Ref+".json"), ev.Ref, ev.Hash)
	case EvidenceScreenshot:
		if !states[ev.Ref] {
			return fmt.Errorf("no state %s in the model", ev.Ref)
		}
		want, ok := res.Index.Screenshots[ev.Ref]
		if !ok {
			return fmt.Errorf("state %s is not in %s", ev.Ref, EvidenceIndexFileName)
		}
		return verifyFile(filepath.Join(res.EvidenceDir, "screenshots", ev.Ref+".png"), ev.Ref, want)
	default:
		return fmt.Errorf("unknown evidence kind %q", ev.Kind)
	}
}

// verifyLine resolves "path:line" under root.
func verifyLine(root string, ev Evidence) error {
	path, lineText, ok := strings.Cut(ev.Ref, ":")
	line, err := strconv.Atoi(lineText)
	if !ok || err != nil || line < 1 {
		return fmt.Errorf("reference is not path:line")
	}
	if !filepath.IsLocal(path) {
		return fmt.Errorf("path %q leaves its root", path)
	}
	data, err := readChecked(filepath.Join(root, filepath.FromSlash(path)), ev.Hash)
	if err != nil {
		return err
	}
	if lines := bytes.Count(data, []byte("\n")) + 1; line > lines {
		return fmt.Errorf("line %d beyond the %d lines of %s", line, lines, path)
	}
	return nil
}

func verifyFile(path, ref, hash string) error {
	if !filepath.IsLocal(ref) {
		return fmt.Errorf("reference %q leaves its root", ref)
	}
	_, err := readChecked(path, hash)
	return err
}

// readChecked reads a file and compares its hash when one is given.
func readChecked(path, hash string) ([]byte, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("missing resource: %w", err)
	}
	if hash != "" && hashOf(data) != hash {
		return nil, fmt.Errorf("hash of %s differs", filepath.Base(path))
	}
	return data, nil
}
