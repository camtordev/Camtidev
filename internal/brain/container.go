package brain

import (
	"bytes"
	"compress/zlib"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"slices"
	"sort"
	"strings"
)

// Layout of a .bto file: magic, section count, one directory entry per section, the zlib-compressed sections
// and the SHA-256 of everything before it.
var magic = []byte{'B', 'T', 'O', 1}

// Section tags, in file order.
var sectionTags = []string{"META", "STRS", "NODE", "EDGE", "INDX"}

const (
	dirEntrySize = 4 + 8 + 4 + 4 + sha256.Size
	headerSize   = 5
)

// Encode packs g into a .bto file. The same graph always gives the same bytes.
func Encode(g Graph) ([]byte, error) {
	enc := newEncoding(g)
	meta := canonical(map[string]any{"format": FileFormat, "graph": GraphFormat, "project": g.Project})
	raw := map[string][]byte{"META": []byte(meta), "STRS": enc.strings(), "NODE": enc.nodeSection(),
		"EDGE": enc.edgeSection(), "INDX": enc.indexSection()}
	return assemble(raw)
}

// encoding holds the string table and the node order of one graph.
type encoding struct {
	g      Graph
	nodeAt map[string]int
	sid    map[string]int
	table  []string
	words  map[string][]int
}

func newEncoding(g Graph) *encoding {
	e := &encoding{g: g, nodeAt: map[string]int{}, sid: map[string]int{}, words: map[string][]int{}}
	set := map[string]bool{"": true, "{}": true}
	for i, n := range g.Nodes {
		e.nodeAt[n.ID] = i
		attrs := canonical(attrsOrEmpty(n.Attrs))
		set[n.ID], set[attrs] = true, true
		for _, w := range Words(n.ID + " " + attrs) {
			e.words[w] = append(e.words[w], i)
		}
	}
	for _, ed := range g.Edges {
		set[canonical(attrsOrEmpty(ed.Attrs))] = true
		e.indexLabels(ed)
	}
	for w := range e.words {
		set[w] = true
	}
	for s := range set {
		e.table = append(e.table, s)
	}
	sort.Strings(e.table)
	for i, s := range e.table {
		e.sid[s] = i
	}
	return e
}

// indexLabels makes the labels of a navigation searchable on the screen they are on: searching the text of a
// link finds where it is.
func (e *encoding) indexLabels(ed Edge) {
	from, ok := e.nodeAt[ed.From]
	if !ok || ed.Rel != RelNavigatesTo {
		return
	}
	var text string
	switch labels := ed.Attrs["labels"].(type) {
	case []string:
		text = strings.Join(labels, " ")
	case []any:
		for _, l := range labels {
			text += fmt.Sprint(l) + " "
		}
	}
	for _, w := range Words(text) {
		e.words[w] = append(e.words[w], from)
	}
}

func attrsOrEmpty(m map[string]any) map[string]any {
	if m == nil {
		return map[string]any{}
	}
	return m
}

func (e *encoding) strings() []byte {
	return bytes.Join(func() [][]byte {
		out := make([][]byte, len(e.table))
		for i, s := range e.table {
			out[i] = []byte(s)
		}
		return out
	}(), []byte{0})
}

func (e *encoding) nodeSection() []byte {
	b := binary.AppendUvarint(nil, uint64(len(e.g.Nodes)))
	for _, n := range e.g.Nodes {
		b = binary.AppendUvarint(b, uint64(slices.Index(Kinds, n.Kind)))
		b = binary.AppendUvarint(b, uint64(e.sid[n.ID]))
		b = binary.AppendUvarint(b, uint64(e.sid[canonical(attrsOrEmpty(n.Attrs))]))
	}
	return b
}

// edgeSection stores the edges grouped by origin (CSR): first the count of edges of every node, then the
// edges in node order.
func (e *encoding) edgeSection() []byte {
	edges := e.orderedEdges()
	counts := make([]int, len(e.g.Nodes))
	for _, ed := range edges {
		counts[e.nodeAt[ed.From]]++
	}
	b := binary.AppendUvarint(nil, uint64(len(edges)))
	for _, c := range counts {
		b = binary.AppendUvarint(b, uint64(c))
	}
	for _, ed := range edges {
		b = binary.AppendUvarint(b, uint64(slices.Index(Rels, ed.Rel)))
		b = binary.AppendUvarint(b, uint64(e.nodeAt[ed.To]))
		b = binary.AppendUvarint(b, uint64(e.sid[canonical(attrsOrEmpty(ed.Attrs))]))
	}
	return b
}

// orderedEdges drops the edges whose ends are not nodes and sorts the rest by origin, relation, target and
// attributes.
func (e *encoding) orderedEdges() []Edge {
	var out []Edge
	for _, ed := range e.g.Edges {
		_, okFrom := e.nodeAt[ed.From]
		_, okTo := e.nodeAt[ed.To]
		if okFrom && okTo && slices.Contains(Rels, ed.Rel) {
			out = append(out, ed)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if x, y := e.nodeAt[a.From], e.nodeAt[b.From]; x != y {
			return x < y
		}
		if x, y := slices.Index(Rels, a.Rel), slices.Index(Rels, b.Rel); x != y {
			return x < y
		}
		if x, y := e.nodeAt[a.To], e.nodeAt[b.To]; x != y {
			return x < y
		}
		return canonical(attrsOrEmpty(a.Attrs)) < canonical(attrsOrEmpty(b.Attrs))
	})
	return out
}

// indexSection is the inverted index: for each word, the nodes that contain it, as deltas.
func (e *encoding) indexSection() []byte {
	words := make([]string, 0, len(e.words))
	for w := range e.words {
		words = append(words, w)
	}
	sort.Strings(words)
	b := binary.AppendUvarint(nil, uint64(len(words)))
	for _, w := range words {
		ids := slices.Compact(slices.Sorted(slices.Values(e.words[w])))
		b = binary.AppendUvarint(b, uint64(e.sid[w]))
		b = binary.AppendUvarint(b, uint64(len(ids)))
		prev := 0
		for _, id := range ids {
			b = binary.AppendUvarint(b, uint64(id-prev))
			prev = id
		}
	}
	return b
}

// assemble compresses the sections, writes the directory and appends the file hash.
func assemble(raw map[string][]byte) ([]byte, error) {
	comp := make(map[string][]byte, len(raw))
	for _, tag := range sectionTags {
		var buf bytes.Buffer
		w, err := zlib.NewWriterLevel(&buf, zlib.BestCompression)
		if err != nil {
			return nil, fmt.Errorf("brain: compress %s: %w", tag, err)
		}
		if _, err := w.Write(raw[tag]); err != nil {
			return nil, fmt.Errorf("brain: compress %s: %w", tag, err)
		}
		if err := w.Close(); err != nil {
			return nil, fmt.Errorf("brain: compress %s: %w", tag, err)
		}
		comp[tag] = buf.Bytes()
	}
	out := append(slices.Clone(magic), byte(len(sectionTags)))
	off := uint64(headerSize + dirEntrySize*len(sectionTags))
	for _, tag := range sectionTags {
		out = append(out, tag...)
		out = binary.LittleEndian.AppendUint64(out, off)
		out = binary.LittleEndian.AppendUint32(out, uint32(len(comp[tag])))
		out = binary.LittleEndian.AppendUint32(out, uint32(len(raw[tag])))
		sum := sha256.Sum256(raw[tag])
		out = append(out, sum[:]...)
		off += uint64(len(comp[tag]))
	}
	for _, tag := range sectionTags {
		out = append(out, comp[tag]...)
	}
	sum := sha256.Sum256(out)
	return append(out, sum[:]...), nil
}
