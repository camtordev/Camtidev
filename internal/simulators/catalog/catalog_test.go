package catalog_test

import (
	"testing"
	"testing/fstest"

	"github.com/camtordev/bunji/internal/simulators/catalog"
	"github.com/camtordev/bunji/simulators"
)

func TestEmbeddedCatalogLoads(t *testing.T) {
	c, err := catalog.Load(simulators.FS)
	if err != nil {
		t.Fatal(err)
	}
	s := c.ForHost("API.Stripe.com:443")
	if s == nil || s.ID != "stripe" {
		t.Fatalf("payments not found: %+v", s)
	}
	if s.Match(catalog.Request{Method: "POST", Path: "/v1/charges"}) == nil ||
		s.Match(catalog.Request{Method: "GET", Path: "/nope"}) != nil {
		t.Fatal("route matching wrong")
	}
	if c.ForHost("example.org") != nil {
		t.Fatal("unknown host must have no simulator")
	}
}

func TestLoadRejectsBadFiles(t *testing.T) {
	cases := map[string]string{
		"unknown field": "id: a\nversion: 1\nhosts: [a.com]\nroutes: []\nfoo: 1\n",
		"no hosts":      "id: a\nversion: 1\nhosts: []\n",
		"bad route":     "id: a\nversion: 1\nhosts: [a.com]\nroutes:\n  - {method: GET, path: x, status: 200}\n",
	}
	for name, body := range cases {
		if _, err := catalog.Load(fstest.MapFS{"a.yaml": {Data: []byte(body)}}); err == nil {
			t.Errorf("%s: want error", name)
		}
	}
	dup := fstest.MapFS{
		"a.yaml": {Data: []byte("id: a\nversion: 1\nhosts: [x.com]\n")},
		"b.yaml": {Data: []byte("id: b\nversion: 1\nhosts: [x.com]\n")},
	}
	if _, err := catalog.Load(dup); err == nil {
		t.Error("duplicate host must fail")
	}
}
