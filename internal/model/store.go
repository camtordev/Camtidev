package model

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
)

// Layout of a stored model directory.
const (
	// ManifestFileName holds the schema version, analysis key, counts and hash of every file.
	ManifestFileName = "manifest.json"
	// EvidenceIndexFileName holds the screenshot hashes, outside the canonical model (D-06).
	EvidenceIndexFileName = "evidence-index.json"
	// EvidenceDirName is the folder with screenshots ("screenshots/<state ID>.png"), network
	// records ("network/<request ID>.json") and introspection outputs.
	EvidenceDirName = "evidence"
)

// Manifest describes a stored model.
type Manifest struct {
	SchemaVersion string         `json:"schema_version"`
	AnalysisKey   string         `json:"analysis_key"`
	Files         []ManifestFile `json:"files"`
}

// ManifestFile is one collection file: its collection, name, number of entities and hash.
type ManifestFile struct {
	Collection string `json:"collection"`
	Name       string `json:"name"`
	Count      int    `json:"count"`
	Hash       string `json:"hash"`
}

// EvidenceIndex maps each state ID to "sha256:<hex>" of its screenshot.
type EvidenceIndex struct {
	Screenshots map[string]string `json:"screenshots"`
}

// dirStore is the Store over a local directory.
type dirStore struct{ v *validator }

// NewStore returns the Store that writes canonical JSON files in a directory.
func NewStore() (Store, error) {
	v, err := newValidator()
	if err != nil {
		return nil, err
	}
	return &dirStore{v: v}, nil
}

// collection is one collection of a model as a pointer to its slice.
type collection struct {
	name  string
	slice any
}

func collectionsOf(m *Model) []collection {
	ptrs := []any{
		&m.Components, &m.Roles, &m.Screens, &m.States, &m.Elements, &m.Fields, &m.Rules, &m.Actions,
		&m.Transitions, &m.Flows, &m.Integrations, &m.Evidence, &m.Facts, &m.Discrepancies,
	}
	names := collectionNames()
	out := make([]collection, len(names))
	for i, n := range names {
		out[i] = collection{name: n, slice: ptrs[i]}
	}
	return out
}

// Save implements Store. It validates every file against the schema before writing anything, so
// an invalid model fails with the path of the invalid field and leaves dir untouched (CA-MOD-01.1).
func (s *dirStore) Save(ctx context.Context, dir string, m *Model) error {
	files := map[string][]byte{}
	man := Manifest{SchemaVersion: m.SchemaVersion, AnalysisKey: m.AnalysisKey}
	for _, c := range collectionsOf(m) {
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("model: save: %w", err)
		}
		data, err := s.encodeCollection(c)
		if err != nil {
			return err
		}
		name := c.name + ".json"
		files[name] = data
		man.Files = append(man.Files, ManifestFile{
			Collection: c.name, Name: name, Count: reflect.ValueOf(c.slice).Elem().Len(), Hash: hashOf(data),
		})
	}
	if err := CheckVersion(m.SchemaVersion); err != nil {
		return err
	}
	if err := CheckIntegrity(m); err != nil {
		return err
	}
	data, err := canonicalJSON(man)
	if err != nil {
		return err
	}
	if err := check(s.v.manifest, ManifestFileName, "", data); err != nil {
		return err
	}
	files[ManifestFileName] = data
	return writeFiles(dir, files)
}

func (s *dirStore) encodeCollection(c collection) ([]byte, error) {
	data, err := canonicalJSON(c.slice)
	if err != nil {
		return nil, err
	}
	schema, err := s.v.collection(c.name)
	if err != nil {
		return nil, err
	}
	if err := check(schema, c.name+".json", "/"+c.name, data); err != nil {
		return nil, err
	}
	return data, nil
}

func writeFiles(dir string, files map[string][]byte) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("model: save: %w", err)
	}
	for name, data := range files {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			return fmt.Errorf("model: save %s: %w", name, err)
		}
	}
	return nil
}

// Load implements Store: it checks the manifest and its schema version first (CA-MOD-01.3), then
// the hash, schema and count of every file, then the integrity of the whole model.
func (s *dirStore) Load(ctx context.Context, dir string) (*Model, error) {
	raw, err := os.ReadFile(filepath.Join(dir, ManifestFileName))
	if err != nil {
		return nil, fmt.Errorf("model: load: %w", err)
	}
	if err := checkVersionOf(raw); err != nil {
		return nil, err
	}
	if err := check(s.v.manifest, ManifestFileName, "", raw); err != nil {
		return nil, err
	}
	var man Manifest
	if err := json.Unmarshal(raw, &man); err != nil {
		return nil, fmt.Errorf("model: load manifest: %w", err)
	}
	m := &Model{SchemaVersion: man.SchemaVersion, AnalysisKey: man.AnalysisKey}
	byName := map[string]collection{}
	for _, c := range collectionsOf(m) {
		byName[c.name] = c
	}
	for _, f := range man.Files {
		if err := ctx.Err(); err != nil {
			return nil, fmt.Errorf("model: load: %w", err)
		}
		if err := s.loadFile(dir, f, byName[f.Collection]); err != nil {
			return nil, err
		}
	}
	if err := CheckIntegrity(m); err != nil {
		return nil, err
	}
	return m, nil
}

func (s *dirStore) loadFile(dir string, f ManifestFile, c collection) error {
	data, err := os.ReadFile(filepath.Join(dir, f.Name))
	if err != nil {
		return fmt.Errorf("model: load: %w", err)
	}
	if hashOf(data) != f.Hash {
		return fmt.Errorf("%w: %s does not match its hash in %s", ErrCorrupt, f.Name, ManifestFileName)
	}
	schema, err := s.v.collection(c.name)
	if err != nil {
		return err
	}
	if err := check(schema, f.Name, "/"+c.name, data); err != nil {
		return err
	}
	if err := json.Unmarshal(data, c.slice); err != nil {
		return fmt.Errorf("model: load %s: %w", f.Name, err)
	}
	if n := reflect.ValueOf(c.slice).Elem().Len(); n != f.Count {
		return fmt.Errorf("%w: %s has %d entities, manifest says %d", ErrCorrupt, f.Name, n, f.Count)
	}
	return nil
}

// WriteEvidenceIndex validates and writes evidence-index.json in dir.
func WriteEvidenceIndex(ctx context.Context, dir string, idx EvidenceIndex) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("model: write evidence index: %w", err)
	}
	if idx.Screenshots == nil {
		idx.Screenshots = map[string]string{}
	}
	v, err := newValidator()
	if err != nil {
		return err
	}
	data, err := canonicalJSON(idx)
	if err != nil {
		return err
	}
	if err := check(v.index, EvidenceIndexFileName, "", data); err != nil {
		return err
	}
	return writeFiles(dir, map[string][]byte{EvidenceIndexFileName: data})
}

// ReadEvidenceIndex reads and validates evidence-index.json from dir; a missing file is an empty
// index.
func ReadEvidenceIndex(ctx context.Context, dir string) (EvidenceIndex, error) {
	if err := ctx.Err(); err != nil {
		return EvidenceIndex{}, fmt.Errorf("model: read evidence index: %w", err)
	}
	data, err := os.ReadFile(filepath.Join(dir, EvidenceIndexFileName))
	if errors.Is(err, os.ErrNotExist) {
		return EvidenceIndex{Screenshots: map[string]string{}}, nil
	}
	if err != nil {
		return EvidenceIndex{}, fmt.Errorf("model: read evidence index: %w", err)
	}
	v, err := newValidator()
	if err != nil {
		return EvidenceIndex{}, err
	}
	if err := check(v.index, EvidenceIndexFileName, "", data); err != nil {
		return EvidenceIndex{}, err
	}
	var idx EvidenceIndex
	if err := json.Unmarshal(data, &idx); err != nil {
		return EvidenceIndex{}, fmt.Errorf("model: read evidence index: %w", err)
	}
	return idx, nil
}

// hashOf returns "sha256:<hex>" of data.
func hashOf(data []byte) string {
	sum := sha256.Sum256(data)
	return "sha256:" + hex.EncodeToString(sum[:])
}
