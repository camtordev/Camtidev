package bto

import (
	"archive/zip"
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"
)

// Limits of a file that is read, so that a broken or hostile file cannot fill the memory.
const (
	maxFile  = 32 << 20
	maxTotal = 512 << 20
)

// ErrInvalid is the error of a file that is not a readable brain.
var ErrInvalid = errors.New("bto: invalid file")

// Encode writes the brain. The same brain always gives the same bytes: fixed order, no dates.
func Encode(b *Brain) ([]byte, error) {
	files := map[string][]byte{}
	for _, k := range Kinds {
		part, err := lines(b.Of(k))
		if err != nil {
			return nil, err
		}
		files["map/"+k+".jsonl"] = part
	}
	for n, c := range b.Captures {
		files["captures/"+n] = c
	}
	m := b.Manifest
	m.Format, m.Files = Format, map[string]string{}
	names := make([]string, 0, len(files))
	for n, c := range files {
		m.Files[n] = hash(c)
		names = append(names, n)
	}
	slices.Sort(names)
	head, err := json.Marshal(m)
	if err != nil {
		return nil, fmt.Errorf("bto: manifest: %w", err)
	}
	var out bytes.Buffer
	z := zip.NewWriter(&out)
	if err := put(z, "manifest.json", head); err != nil {
		return nil, err
	}
	for _, n := range names {
		if err := put(z, n, files[n]); err != nil {
			return nil, err
		}
	}
	if err := z.Close(); err != nil {
		return nil, fmt.Errorf("bto: close: %w", err)
	}
	return out.Bytes(), nil
}

func lines(rs []Record) ([]byte, error) {
	slices.SortFunc(rs, func(a, b Record) int { return strings.Compare(a.ID, b.ID) })
	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false)
	for _, r := range rs {
		if err := enc.Encode(r); err != nil {
			return nil, fmt.Errorf("bto: record %s: %w", r.ID, err)
		}
	}
	return out.Bytes(), nil
}

func put(z *zip.Writer, name string, data []byte) error {
	h := &zip.FileHeader{Name: name, Method: zip.Deflate, Modified: time.Date(1980, 1, 1, 0, 0, 0, 0, time.UTC)}
	w, err := z.CreateHeader(h)
	if err == nil {
		_, err = w.Write(data)
	}
	if err != nil {
		return fmt.Errorf("bto: write %s: %w", name, err)
	}
	return nil
}

func hash(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

// Decode reads a brain and checks the hash of every file.
func Decode(data []byte) (*Brain, error) {
	files, err := unzip(data)
	if err != nil {
		return nil, err
	}
	b := &Brain{Captures: map[string][]byte{}}
	if err := json.Unmarshal(files["manifest.json"], &b.Manifest); err != nil {
		return nil, fmt.Errorf("%w: manifest: %w", ErrInvalid, err)
	}
	if b.Manifest.Format != Format {
		return nil, fmt.Errorf("%w: format %q", ErrInvalid, b.Manifest.Format)
	}
	if len(files)-1 != len(b.Manifest.Files) {
		return nil, fmt.Errorf("%w: the files do not match the manifest", ErrInvalid)
	}
	for n, want := range b.Manifest.Files {
		if c, ok := files[n]; !ok || hash(c) != want {
			return nil, fmt.Errorf("%w: %s was changed", ErrInvalid, n)
		}
		if c, ok := strings.CutPrefix(n, "captures/"); ok {
			b.Captures[c] = files[n]
		}
	}
	for _, k := range Kinds {
		rs, err := records(files["map/"+k+".jsonl"])
		if err != nil {
			return nil, fmt.Errorf("%w: %s: %w", ErrInvalid, k, err)
		}
		b.Records = append(b.Records, rs...)
	}
	return b, nil
}

func unzip(data []byte) (map[string][]byte, error) {
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	files, total := map[string][]byte{}, 0
	for _, f := range z.File {
		r, err := f.Open()
		if err != nil {
			return nil, fmt.Errorf("%w: %s: %w", ErrInvalid, f.Name, err)
		}
		c, err := io.ReadAll(io.LimitReader(r, maxFile+1))
		_ = r.Close()
		total += len(c)
		if err != nil || len(c) > maxFile || total > maxTotal {
			return nil, fmt.Errorf("%w: %s is unreadable or too big", ErrInvalid, f.Name)
		}
		if _, dup := files[f.Name]; dup {
			return nil, fmt.Errorf("%w: %s is repeated", ErrInvalid, f.Name)
		}
		files[f.Name] = c
	}
	return files, nil
}

func records(data []byte) ([]Record, error) {
	var out []Record
	s := bufio.NewScanner(bytes.NewReader(data))
	s.Buffer(nil, maxFile)
	for s.Scan() {
		var r Record
		if err := json.Unmarshal(s.Bytes(), &r); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, s.Err()
}
