package pipeline

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"slices"
)

// ManifestFormatVersion is the format version of the per-stage manifest.
const ManifestFormatVersion = 1

// ArtifactRecord is an artifact with the SHA-256 of its content (hex). For a directory the hash covers the
// sorted relative paths and contents of its regular files.
type ArtifactRecord struct {
	ArtifactRef
	SHA256 string `json:"sha256"`
}

// Manifest records what a completed stage read and wrote (CA-ORQ-02.1). It is canonical: no timestamps, and
// records follow the order the stage declares. A stage directory without a valid manifest is incomplete.
type Manifest struct {
	FormatVersion int              `json:"formatVersion"`
	Stage         string           `json:"stage"`
	Inputs        []ArtifactRecord `json:"inputs"`
	Outputs       []ArtifactRecord `json:"outputs"`
}

// ReadManifest reads the manifest of stage. It fails with ErrInvalidManifest when it is absent or unreadable.
func (w Workspace) ReadManifest(ctx context.Context, stage string) (Manifest, error) {
	if err := ctx.Err(); err != nil {
		return Manifest{}, fmt.Errorf("pipeline: read manifest: %w", err)
	}
	if err := validateStageName(stage); err != nil {
		return Manifest{}, err
	}
	data, err := os.ReadFile(w.manifestPath(stage))
	if err != nil {
		return Manifest{}, fmt.Errorf("%w: stage %q: %w", ErrInvalidManifest, stage, err)
	}
	var m Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return Manifest{}, fmt.Errorf("%w: stage %q: %w", ErrInvalidManifest, stage, err)
	}
	if m.FormatVersion != ManifestFormatVersion || m.Stage != stage {
		return Manifest{}, fmt.Errorf("%w: stage %q: format v%d of stage %q", ErrInvalidManifest, stage,
			m.FormatVersion, m.Stage)
	}
	return m, nil
}

// resolveInput returns the record of an input artifact after checking that its producer completed, that the
// format version matches and that the content still has the recorded hash (CA-ORQ-02.2).
func (w Workspace) resolveInput(ctx context.Context, ref ArtifactRef) (ArtifactRecord, error) {
	m, err := w.ReadManifest(ctx, ref.Stage)
	if err != nil {
		return ArtifactRecord{}, fmt.Errorf("%w %s: stage %q has not completed", ErrMissingInput, ref, ref.Stage)
	}
	i := slices.IndexFunc(m.Outputs, func(r ArtifactRecord) bool { return r.Name == ref.Name })
	if i < 0 {
		return ArtifactRecord{}, fmt.Errorf("%w %s: not produced by stage %q", ErrMissingInput, ref, ref.Stage)
	}
	rec := m.Outputs[i]
	if rec.FormatVersion != ref.FormatVersion {
		return ArtifactRecord{}, fmt.Errorf("%w %s: found format v%d", ErrMissingInput, ref, rec.FormatVersion)
	}
	sum, err := hashArtifact(ctx, w.ArtifactPath(ref))
	if err != nil || sum != rec.SHA256 {
		return ArtifactRecord{}, fmt.Errorf("%w %s: content absent or changed", ErrMissingInput, ref)
	}
	return rec, nil
}

// resolveInputs resolves every input of a stage, in declared order.
func (w Workspace) resolveInputs(ctx context.Context, refs []ArtifactRef) ([]ArtifactRecord, error) {
	recs := make([]ArtifactRecord, 0, len(refs))
	for _, ref := range refs {
		rec, err := w.resolveInput(ctx, ref)
		if err != nil {
			return nil, err
		}
		recs = append(recs, rec)
	}
	return recs, nil
}

// hashOutputs hashes every declared output; a missing one fails with ErrMissingOutput.
func (w Workspace) hashOutputs(ctx context.Context, refs []ArtifactRef) ([]ArtifactRecord, error) {
	recs := make([]ArtifactRecord, 0, len(refs))
	for _, ref := range refs {
		sum, err := hashArtifact(ctx, w.ArtifactPath(ref))
		if err != nil {
			return nil, fmt.Errorf("%w %s: %w", ErrMissingOutput, ref, err)
		}
		recs = append(recs, ArtifactRecord{ArtifactRef: ref, SHA256: sum})
	}
	return recs, nil
}

// isComplete reports whether the stage directory holds a manifest that matches the declared outputs, the
// current inputs and the content on disk, so the stage can be skipped on resume (CA-ORQ-03.1).
func (w Workspace) isComplete(ctx context.Context, s Stage, inputs []ArtifactRecord) bool {
	m, err := w.ReadManifest(ctx, s.Name())
	if err != nil || !slices.Equal(m.Inputs, inputs) {
		return false
	}
	outputs, err := w.hashOutputs(ctx, s.Outputs())
	return err == nil && slices.Equal(m.Outputs, outputs)
}

// refreshOutputs records in the manifest of a revived stage the outputs as they are now: a revival may rewrite
// one, such as system.json with the port of the new system, and the stages after it must read it, not fail with
// "content absent or changed". Its inputs did not change, so the stage itself stays reusable.
func (w Workspace) refreshOutputs(ctx context.Context, s Stage) error {
	m, err := w.ReadManifest(ctx, s.Name())
	if err != nil {
		return err
	}
	if m.Outputs, err = w.hashOutputs(ctx, s.Outputs()); err != nil {
		return err
	}
	return w.writeManifest(m)
}

func (w Workspace) writeManifest(m Manifest) error {
	return writeJSONAtomic(w.manifestPath(m.Stage), m)
}
