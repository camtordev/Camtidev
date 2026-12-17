package manifest

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// FileName is the name of the manifest at the root of a package.
const FileName = "manifest.json"

// FormatVersion is the version of the manifest format.
const FormatVersion = 1

// Names of the six components every package has (CA-EMP-01.1).
const (
	ComponentSystemImages = "system-images"
	ComponentReplica      = "replica-server"
	ComponentAgent        = "agent"
	ComponentModel        = "published-model"
	ComponentData         = "data-template"
	ComponentConfig       = "configuration"
)

// Required lists the components a package must have, in order.
var Required = []string{ComponentSystemImages, ComponentReplica, ComponentAgent, ComponentModel, ComponentData,
	ComponentConfig}

var (
	// ErrIntegrity reports a package whose content does not match its manifest (CA-EMP-01.3).
	ErrIntegrity = errors.New("manifest: integrity check failed")
	// ErrInvalid reports a manifest that cannot be read or lacks a component.
	ErrInvalid = errors.New("manifest: invalid manifest")
)

// Image is one container image of a component, referenced by digest, never by tag.
type Image struct {
	// Service is the compose service that runs the image.
	Service string `json:"service"`
	// Ref is the reference used in compose.yml: name@sha256:… or the image ID sha256:… for exported images.
	Ref string `json:"ref"`
}

// Component is one part of the package: files (hashed) and images (pinned by digest).
type Component struct {
	Name string `json:"name"`
	// Paths are files or folders relative to the package root, with forward slashes.
	Paths []string `json:"paths,omitempty"`
	// SHA256 is the hash of Paths, computed by Hash; empty when the component has only images.
	SHA256 string `json:"sha256,omitempty"`
	// Images are the images of the component.
	Images []Image `json:"images,omitempty"`
	// Note explains a component that lives inside another one, such as the agent.
	Note string `json:"note,omitempty"`
}

// Manifest is manifest.json.
type Manifest struct {
	FormatVersion int         `json:"formatVersion"`
	Version       string      `json:"version"`
	ToolVersion   string      `json:"toolVersion"`
	ProjectSHA    string      `json:"projectSha"`
	Components    []Component `json:"components"`
}

// Version combines the SHA of the project and the version of the tool (CA-EMP-01.2).
func Version(projectSHA, toolVersion string) string {
	sha := projectSHA
	if len(sha) > 12 {
		sha = sha[:12]
	}
	return sha + "-" + strings.ReplaceAll(toolVersion, "/", "-")
}

// Seal hashes the files of every component of m under dir and writes the manifest; it is the last step of
// the packager.
func Seal(dir string, m Manifest) (Manifest, error) {
	m.FormatVersion = FormatVersion
	if err := check(m); err != nil {
		return Manifest{}, err
	}
	for i, c := range m.Components {
		if len(c.Paths) == 0 {
			continue
		}
		h, err := Hash(dir, c.Paths)
		if err != nil {
			return Manifest{}, err
		}
		m.Components[i].SHA256 = h
	}
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return Manifest{}, fmt.Errorf("manifest: encode: %w", err)
	}
	if err := os.WriteFile(filepath.Join(dir, FileName), append(data, '\n'), 0o600); err != nil {
		return Manifest{}, fmt.Errorf("manifest: write: %w", err)
	}
	return m, nil
}

// Read reads and checks the manifest of the package at dir.
func Read(dir string) (Manifest, error) {
	data, err := os.ReadFile(filepath.Join(dir, FileName))
	if err != nil {
		return Manifest{}, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	var m Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return Manifest{}, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	if m.FormatVersion != FormatVersion {
		return Manifest{}, fmt.Errorf("%w: format version %d", ErrInvalid, m.FormatVersion)
	}
	return m, check(m)
}

// Verify recomputes the hash of every component of the package at dir and fails with ErrIntegrity naming
// the first component that changed.
func Verify(dir string) (Manifest, error) {
	m, err := Read(dir)
	if err != nil {
		return Manifest{}, err
	}
	for _, c := range m.Components {
		if len(c.Paths) == 0 {
			continue
		}
		h, err := Hash(dir, c.Paths)
		if err != nil {
			return Manifest{}, fmt.Errorf("%w: component %s: %w", ErrIntegrity, c.Name, err)
		}
		if h != c.SHA256 {
			return Manifest{}, fmt.Errorf("%w: component %s changed", ErrIntegrity, c.Name)
		}
	}
	return m, nil
}

// check fails when a required component is missing or an image is referenced by tag.
func check(m Manifest) error {
	names := map[string]bool{}
	for _, c := range m.Components {
		names[c.Name] = true
		for _, img := range c.Images {
			if !pinned(img.Ref) {
				return fmt.Errorf("%w: image %q of %s is not referenced by digest", ErrInvalid, img.Ref, c.Name)
			}
		}
	}
	for _, r := range Required {
		if !names[r] {
			return fmt.Errorf("%w: missing component %s", ErrInvalid, r)
		}
	}
	return nil
}

// pinned reports whether ref names an image by content: name@sha256:… or sha256:….
func pinned(ref string) bool {
	return strings.HasPrefix(ref, "sha256:") || strings.Contains(ref, "@sha256:")
}

// Hash returns the SHA-256 of the files under paths: each file contributes its relative path and its hash,
// in sorted order, so the result does not depend on the walk order or on timestamps.
func Hash(dir string, paths []string) (string, error) {
	var files []string
	for _, p := range paths {
		root := filepath.Join(dir, filepath.FromSlash(p))
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if !d.IsDir() {
				files = append(files, path)
			}
			return nil
		})
		if err != nil {
			return "", fmt.Errorf("manifest: walk %s: %w", p, err)
		}
	}
	slices.Sort(files)
	sum := sha256.New()
	for _, f := range files {
		rel, err := filepath.Rel(dir, f)
		if err != nil {
			return "", fmt.Errorf("manifest: %w", err)
		}
		fh, err := fileHash(f)
		if err != nil {
			return "", err
		}
		_, _ = fmt.Fprintf(sum, "%s %s\n", filepath.ToSlash(rel), fh)
	}
	return hex.EncodeToString(sum.Sum(nil)), nil
}

func fileHash(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("manifest: open: %w", err)
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", fmt.Errorf("manifest: read %s: %w", path, err)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
