// Package codefile reads the source files that the code readers of the analysis need whole, and turns their lines into
// evidence (HU-ANA-04, CA-ANA-04.2).
package codefile

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/camtordev/bunji/internal/model"
)

const (
	// maxBytes is the largest file read; a bigger one is generated code.
	maxBytes = 1 << 20
	// maxExcerpt is the longest line that an evidence quotes.
	maxExcerpt = 200
)

// skipDirs hold dependencies, build output or tests, never the code that runs.
var skipDirs = []string{".git", "node_modules", "vendor", "target", "build", "dist", "testdata"}

// File is one source file.
type File struct {
	// Rel is the path relative to the project root, with "/".
	Rel string
	// Src is the content.
	Src   []byte
	hash  string
	lines []string
}

// New returns the file with a content.
func New(rel string, src []byte) *File {
	sum := sha256.Sum256(src)
	return &File{Rel: rel, Src: src, hash: "sha256:" + hex.EncodeToString(sum[:]),
		lines: strings.Split(string(src), "\n")}
}

// Load reads the files under root whose name keep accepts, in path order; dir is the root of the project, the one that
// evidences are relative to. A file that cannot be read is skipped.
func Load(ctx context.Context, dir, root string, keep func(name string) bool) ([]*File, error) {
	var out []*File
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if cerr := ctx.Err(); cerr != nil {
			return cerr
		}
		if d.IsDir() {
			if p != root && slices.Contains(skipDirs, d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() || !keep(d.Name()) {
			return nil
		}
		if f := read(dir, p); f != nil {
			out = append(out, f)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("codefile: %w", err)
	}
	return out, nil
}

// read returns the file at p, or nil when it is too large or cannot be read.
func read(dir, p string) *File {
	info, err := os.Stat(p)
	if err != nil || info.Size() > maxBytes {
		return nil
	}
	src, err := os.ReadFile(p)
	if err != nil {
		return nil
	}
	rel, err := filepath.Rel(dir, p)
	if err != nil {
		return nil
	}
	return New(filepath.ToSlash(rel), src)
}

// Evidence is the evidence of a line, counted from 1.
func (f *File) Evidence(line int) model.Evidence {
	text := ""
	if line >= 1 && line <= len(f.lines) {
		text = strings.TrimSpace(f.lines[line-1])
	}
	if len(text) > maxExcerpt {
		text = strings.ToValidUTF8(text[:maxExcerpt], "")
	}
	return model.Evidence{Kind: model.EvidenceCode, Ref: f.Rel + ":" + strconv.Itoa(line), Hash: f.hash, Excerpt: text}
}
