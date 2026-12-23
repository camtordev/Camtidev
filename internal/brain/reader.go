package brain

import (
	"bytes"
	"compress/zlib"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"sort"
)

// ErrCorrupt reports a .bto file that is not one, or whose content does not match its hashes.
var ErrCorrupt = errors.New("brain: corrupt .bto file")

// File is a decoded brain.
type File struct {
	Meta  map[string]any
	Nodes []Node
	Edges []Edge
	// index maps a word to the positions of the nodes that contain it.
	index map[string][]int
}

// Decode reads a .bto file, checking its magic, the hash of the whole file and the hash of every section.
func Decode(data []byte) (*File, error) {
	if len(data) < headerSize+sha256.Size || !bytes.Equal(data[:4], magic) {
		return nil, fmt.Errorf("%w: bad header", ErrCorrupt)
	}
	body := data[:len(data)-sha256.Size]
	if sum := sha256.Sum256(body); !bytes.Equal(sum[:], data[len(body):]) {
		return nil, fmt.Errorf("%w: file hash", ErrCorrupt)
	}
	sections, err := readSections(body)
	if err != nil {
		return nil, err
	}
	f := &File{}
	if err := json.Unmarshal(sections["META"], &f.Meta); err != nil {
		return nil, fmt.Errorf("%w: META: %v", ErrCorrupt, err)
	}
	table := bytes.Split(sections["STRS"], []byte{0})
	r := &varints{b: sections["NODE"]}
	if f.Nodes, err = readNodes(r, table); err != nil {
		return nil, err
	}
	if f.Edges, err = readEdges(&varints{b: sections["EDGE"]}, table, f.Nodes); err != nil {
		return nil, err
	}
	f.index, err = readIndex(&varints{b: sections["INDX"]}, table)
	return f, err
}

func readSections(body []byte) (map[string][]byte, error) {
	n := int(body[4])
	if len(body) < headerSize+n*dirEntrySize {
		return nil, fmt.Errorf("%w: directory", ErrCorrupt)
	}
	out := map[string][]byte{}
	for i := 0; i < n; i++ {
		p := headerSize + i*dirEntrySize
		tag := string(body[p : p+4])
		off := binary.LittleEndian.Uint64(body[p+4:])
		clen := uint64(binary.LittleEndian.Uint32(body[p+12:]))
		rlen := int(binary.LittleEndian.Uint32(body[p+16:]))
		if off+clen > uint64(len(body)) {
			return nil, fmt.Errorf("%w: section %s out of range", ErrCorrupt, tag)
		}
		raw, err := inflate(body[off : off+clen])
		if err != nil || len(raw) != rlen {
			return nil, fmt.Errorf("%w: section %s", ErrCorrupt, tag)
		}
		if sum := sha256.Sum256(raw); !bytes.Equal(sum[:], body[p+20:p+20+sha256.Size]) {
			return nil, fmt.Errorf("%w: section %s hash", ErrCorrupt, tag)
		}
		out[tag] = raw
	}
	return out, nil
}

func inflate(b []byte) ([]byte, error) {
	r, err := zlib.NewReader(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	defer func() { _ = r.Close() }()
	return io.ReadAll(r)
}

// varints reads unsigned LEB128 numbers and remembers the first error.
type varints struct {
	b   []byte
	err error
}

func (v *varints) next() int {
	if v.err != nil {
		return 0
	}
	n, size := binary.Uvarint(v.b)
	if size <= 0 {
		v.err = fmt.Errorf("%w: truncated number", ErrCorrupt)
		return 0
	}
	v.b = v.b[size:]
	return int(n)
}

func str(table [][]byte, i int) (string, error) {
	if i < 0 || i >= len(table) {
		return "", fmt.Errorf("%w: string %d", ErrCorrupt, i)
	}
	return string(table[i]), nil
}

func attrsAt(table [][]byte, i int) (map[string]any, error) {
	s, err := str(table, i)
	if err != nil {
		return nil, err
	}
	m := map[string]any{}
	if s != "" {
		if err := json.Unmarshal([]byte(s), &m); err != nil {
			return nil, fmt.Errorf("%w: attributes: %v", ErrCorrupt, err)
		}
	}
	return m, nil
}

func readNodes(r *varints, table [][]byte) ([]Node, error) {
	n := r.next()
	nodes := make([]Node, 0, n)
	for i := 0; i < n && r.err == nil; i++ {
		k, id, a := r.next(), r.next(), r.next()
		if k >= len(Kinds) {
			return nil, fmt.Errorf("%w: node kind %d", ErrCorrupt, k)
		}
		ids, err := str(table, id)
		if err != nil {
			return nil, err
		}
		attrs, err := attrsAt(table, a)
		if err != nil {
			return nil, err
		}
		nodes = append(nodes, Node{ID: ids, Kind: Kinds[k], Attrs: attrs})
	}
	return nodes, r.err
}

func readEdges(r *varints, table [][]byte, nodes []Node) ([]Edge, error) {
	m := r.next()
	counts := make([]int, len(nodes))
	for i := range counts {
		counts[i] = r.next()
	}
	edges := make([]Edge, 0, m)
	for from, c := range counts {
		for j := 0; j < c && r.err == nil; j++ {
			rel, to, a := r.next(), r.next(), r.next()
			if rel >= len(Rels) || to >= len(nodes) {
				return nil, fmt.Errorf("%w: edge", ErrCorrupt)
			}
			attrs, err := attrsAt(table, a)
			if err != nil {
				return nil, err
			}
			edges = append(edges, Edge{From: nodes[from].ID, Rel: Rels[rel], To: nodes[to].ID, Attrs: attrs})
		}
	}
	return edges, r.err
}

func readIndex(r *varints, table [][]byte) (map[string][]int, error) {
	n := r.next()
	idx := make(map[string][]int, n)
	for i := 0; i < n && r.err == nil; i++ {
		w, err := str(table, r.next())
		if err != nil {
			return nil, err
		}
		c, cur := r.next(), 0
		for j := 0; j < c && r.err == nil; j++ {
			cur += r.next()
			idx[w] = append(idx[w], cur)
		}
	}
	return idx, r.err
}

// Search returns the nodes that contain the most words of text, best first; ties keep the node order.
func (f *File) Search(text string) []Node {
	hits := map[int]int{}
	for _, w := range Words(text) {
		for _, i := range f.index[w] {
			hits[i]++
		}
	}
	pos := make([]int, 0, len(hits))
	for i := range hits {
		pos = append(pos, i)
	}
	sort.Slice(pos, func(a, b int) bool {
		if hits[pos[a]] != hits[pos[b]] {
			return hits[pos[a]] > hits[pos[b]]
		}
		return pos[a] < pos[b]
	})
	out := make([]Node, 0, len(pos))
	for _, i := range pos {
		if i < len(f.Nodes) {
			out = append(out, f.Nodes[i])
		}
	}
	return out
}

// Path returns the shortest chain of navigates_to edges from one route to another that role may follow; an
// empty role follows every edge. It returns nil when there is no way.
func (f *File) Path(from, to, role string) []Edge {
	start, goal := ScreenID(from), ScreenID(to)
	adj := map[string][]Edge{}
	for _, e := range f.Edges {
		if e.Rel == RelNavigatesTo && allows(e, role) {
			adj[e.From] = append(adj[e.From], e)
		}
	}
	prev := map[string]*Edge{start: nil}
	queue := []string{start}
	for len(queue) > 0 {
		n := queue[0]
		queue = queue[1:]
		for i := range adj[n] {
			e := adj[n][i]
			if _, seen := prev[e.To]; !seen {
				prev[e.To], queue = &e, append(queue, e.To)
			}
		}
	}
	if _, ok := prev[goal]; !ok || start == goal {
		return nil
	}
	var path []Edge
	for n := goal; prev[n] != nil; n = prev[n].From {
		path = append([]Edge{*prev[n]}, path...)
	}
	return path
}

func allows(e Edge, role string) bool {
	if role == "" {
		return true
	}
	switch roles := e.Attrs["roles"].(type) {
	case []any:
		return len(roles) == 0 || slices.Contains(roles, any(role))
	case []string:
		return len(roles) == 0 || slices.Contains(roles, role)
	}
	return true
}
