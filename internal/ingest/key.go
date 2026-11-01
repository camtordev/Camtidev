package ingest

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
)

// keyFormat versions the encoding of the key components; changing it changes every key.
const keyFormat = "camtidev-analysis-key-v1"

// KeyParts are the components of the analysis key (HU-ING-03).
type KeyParts struct {
	// RepoID is the normalized identity of the repository (see NormalizeRepoID).
	RepoID string
	// SHA is the commit that was materialized.
	SHA string
	// ToolVersion is the version of camtidev.
	ToolVersion string
	// ConfigHash is the hash of the canonical config.yml.
	ConfigHash string
	// DirtyHash is the hash of the uncommitted changes; empty for a commit or a clean current state.
	DirtyHash string
}

// Key returns the analysis key: the hex SHA-256 of the components, each one length-prefixed so no two
// different sets of components encode alike (CA-ING-03.1, CA-ING-03.2). It is a valid workspace name.
func Key(p KeyParts) string {
	h := sha256.New()
	for _, part := range []string{keyFormat, p.RepoID, p.SHA, p.ToolVersion, p.ConfigHash, p.DirtyHash} {
		_, _ = fmt.Fprintf(h, "%d:%s\n", len(part), part)
	}
	return hex.EncodeToString(h.Sum(nil))
}

// NormalizeRepoID returns the identity of a local repository: file:// plus its absolute, cleaned
// path with symbolic links resolved, so two spellings of the same folder give the same key.
func NormalizeRepoID(root string) string {
	return "file://" + filepath.ToSlash(filepath.Clean(root))
}

// change is one uncommitted path of the current state and the hash of its content in the copy;
// an empty sum means the path was deleted.
type change struct {
	path string
	sum  string
}

// dirtyHash hashes the changed paths and their content, in path order (CA-ING-03.3). No changes
// give an empty hash, so a clean current state has the key of its commit.
func dirtyHash(changes []change) string {
	if len(changes) == 0 {
		return ""
	}
	sorted := slices.Clone(changes)
	slices.SortFunc(sorted, func(a, b change) int { return strings.Compare(a.path, b.path) })
	h := sha256.New()
	for _, c := range sorted {
		sum := c.sum
		if sum == "" {
			sum = "deleted"
		}
		_, _ = fmt.Fprintf(h, "%s\x00%s\n", c.path, sum)
	}
	return hex.EncodeToString(h.Sum(nil))
}
