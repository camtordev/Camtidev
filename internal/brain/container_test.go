package brain

import (
	"bytes"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBrain_EncodeDecodeRoundTrip(t *testing.T) {
	g := Build(crmInput())
	data, err := Encode(g)
	require.NoError(t, err)
	f, err := Decode(data)
	require.NoError(t, err)
	require.Len(t, f.Nodes, len(g.Nodes))
	for i, n := range g.Nodes {
		assert.Equal(t, n.ID, f.Nodes[i].ID)
		assert.Equal(t, n.Kind, f.Nodes[i].Kind)
		assert.JSONEq(t, canonical(n.Attrs), canonical(f.Nodes[i].Attrs), n.ID)
	}
	want := map[string]bool{}
	for _, e := range g.Edges {
		want[e.From+" "+e.Rel+" "+e.To+" "+canonical(attrsOrEmpty(e.Attrs))] = true
	}
	got := map[string]bool{}
	for _, e := range f.Edges {
		got[e.From+" "+e.Rel+" "+e.To+" "+canonical(e.Attrs)] = true
	}
	assert.Equal(t, want, got)
	project := f.Meta["project"].(map[string]any)
	assert.Equal(t, "abc123", project["commit"], "the brain names the commit it describes")
	assert.Equal(t, FileFormat, f.Meta["format"])
}

func TestBrain_SameGraphSameBytes(t *testing.T) {
	a, err := Encode(Build(crmInput()))
	require.NoError(t, err)
	b, err := Encode(Build(crmInput()))
	require.NoError(t, err)
	assert.True(t, bytes.Equal(a, b))
}

func TestBrain_DecodeRejectsDamagedFiles(t *testing.T) {
	data, err := Encode(Build(crmInput()))
	require.NoError(t, err)
	flipped := bytes.Clone(data)
	flipped[len(flipped)/2] ^= 0xff
	cases := map[string][]byte{
		"flipped byte": flipped,
		"truncated":    data[:len(data)-10],
		"bad magic":    append([]byte("XXXX"), data[4:]...),
		"empty":        nil,
	}
	for name, d := range cases {
		_, err := Decode(d)
		assert.True(t, errors.Is(err, ErrCorrupt), name)
	}
}

func TestBrain_SearchIgnoresAccentsAndCase(t *testing.T) {
	f := decoded(t)
	hits := f.Search("PEREZ")
	require.NotEmpty(t, hits)
	assert.Equal(t, "screen:/clientes", hits[0].ID, "a link label is found on the screen where the link is")
	assert.Empty(t, f.Search("zz"), "words shorter than three letters are not indexed")
	assert.Equal(t, "field:/clientes#email", f.Search("email obligatorio")[0].ID)
}

func TestBrain_PathFollowsTheRole(t *testing.T) {
	f := decoded(t)
	p := f.Path("/login", "/clientes/{id}", "staff")
	require.Len(t, p, 2)
	assert.Equal(t, "screen:/clientes", p[0].To)
	assert.Nil(t, f.Path("/login", "/clientes/1", "admin"), "admin never logged in through that form")
	assert.Nil(t, f.Path("/clientes", "/login", ""))
}

func decoded(t *testing.T) *File {
	t.Helper()
	data, err := Encode(Build(crmInput()))
	require.NoError(t, err)
	f, err := Decode(data)
	require.NoError(t, err)
	return f
}
