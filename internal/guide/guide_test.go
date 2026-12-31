package guide

import (
	"os"
	"strings"
	"testing"

	"github.com/camtordev/bunji/internal/bto"
)

func TestHTML(t *testing.T) {
	b := &bto.Brain{Manifest: bto.Manifest{Name: "x"}, Records: []bto.Record{{ID: "screen:/a", Kind: "screen",
		Title: "</script><b>"}}}
	page, err := HTML(b)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(page), "</script>") != 1 || strings.Contains(string(page), "__DATA__") {
		t.Fatal("a text of the system can close the script")
	}
}

// TestFromFile makes the page of the brain of BTO_FILE, to look at it.
func TestFromFile(t *testing.T) {
	name := os.Getenv("BTO_FILE")
	if name == "" {
		t.Skip("set BTO_FILE")
	}
	data, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	b, err := bto.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	page, err := HTML(b)
	if err == nil {
		err = os.WriteFile(name+".html", page, 0o600)
	}
	if err != nil {
		t.Fatal(err)
	}
}

// The page of a file asks nothing to the network, and the one of a server only to that server.
func TestServedPageAsksItsServer(t *testing.T) {
	b := &bto.Brain{Manifest: bto.Manifest{Name: "shop"}}
	file, err := HTML(b)
	if err != nil {
		t.Fatal(err)
	}
	served, err := Served(b)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(file), "connect-src") || !strings.Contains(string(served), "connect-src 'self'") {
		t.Error("the policy of a page does not say where it can ask")
	}
}
