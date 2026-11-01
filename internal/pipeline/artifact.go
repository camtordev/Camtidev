package pipeline

import (
	"fmt"
	"path"
	"path/filepath"
	"strings"
)

// manifestFile is the per-stage manifest name, reserved inside every stage directory.
const manifestFile = ".manifest.json"

// logsDir is the workspace directory with one log file per stage, reserved as a stage name.
const logsDir = "logs"

// ArtifactRef names an artifact of a stage and the format version its consumers expect (CA-ORQ-02.1).
type ArtifactRef struct {
	// Stage is the stage that produces the artifact.
	Stage string `json:"stage"`
	// Name is the slash-separated path of the artifact inside the stage directory; a file or a directory.
	Name string `json:"name"`
	// FormatVersion is the version of the artifact format. It must be at least 1.
	FormatVersion int `json:"formatVersion"`
}

// String returns "stage/name@vN", the form used in error messages.
func (r ArtifactRef) String() string {
	return fmt.Sprintf("%s/%s@v%d", r.Stage, r.Name, r.FormatVersion)
}

func validateArtifactRef(r ArtifactRef) error {
	if err := validateStageName(r.Stage); err != nil {
		return err
	}
	if r.FormatVersion < 1 {
		return fmt.Errorf("%w: artifact %s needs a format version >= 1", ErrInvalidName, r)
	}
	return validateArtifactName(r.Name)
}

func validateArtifactName(name string) error {
	ok := name != "" && !strings.Contains(name, `\`) && path.Clean(name) == name &&
		filepath.IsLocal(filepath.FromSlash(name))
	if !ok {
		return fmt.Errorf("%w: artifact name %q must be a clean relative path", ErrInvalidName, name)
	}
	if first, _, _ := strings.Cut(name, "/"); first == manifestFile {
		return fmt.Errorf("%w: artifact name %q is reserved", ErrInvalidName, name)
	}
	return nil
}

// validateStageName accepts lowercase ASCII letters, digits and '-', starting with a letter.
func validateStageName(name string) error {
	if !isSegment(name, false) || name == logsDir {
		return fmt.Errorf("%w: stage name %q", ErrInvalidName, name)
	}
	return nil
}

// validateAnalysisKey accepts ASCII letters, digits, '.', '_' and '-', starting with a letter or digit.
func validateAnalysisKey(key string) error {
	if !isSegment(key, true) {
		return fmt.Errorf("%w: analysis key %q", ErrInvalidName, key)
	}
	return nil
}

func isSegment(s string, key bool) bool {
	if s == "" || len(s) > 128 {
		return false
	}
	for i, c := range s {
		if !segmentRune(c, i == 0, key) {
			return false
		}
	}
	return true
}

func segmentRune(c rune, first, key bool) bool {
	lower := c >= 'a' && c <= 'z'
	digit := c >= '0' && c <= '9'
	if !key {
		return lower || (!first && (digit || c == '-'))
	}
	upper := c >= 'A' && c <= 'Z'
	if lower || upper || digit {
		return true
	}
	return !first && (c == '.' || c == '_' || c == '-')
}
