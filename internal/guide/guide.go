// Package guide makes, from a brain and nothing else, one HTML file that answers questions and shows the steps.
//
// The page has no server and asks nothing to the network. What the brain does not have, it says that it does not know.
package guide

import (
	"bytes"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/camtordev/bunji/internal/bto"
)

//go:embed page.html
var page string

// HTML returns the page of a brain, which answers by itself, without a server.
func HTML(b *bto.Brain) ([]byte, error) { return render(b, false) }

// Served returns the page of a brain that asks the server where it comes from, which can have an LLM behind.
func Served(b *bto.Brain) ([]byte, error) { return render(b, true) }

func render(b *bto.Brain, served bool) ([]byte, error) {
	captures := make(map[string]string, len(b.Captures))
	for n, c := range b.Captures {
		captures[n] = "data:image/png;base64," + base64.StdEncoding.EncodeToString(c)
	}
	var data bytes.Buffer
	enc := json.NewEncoder(&data) // It writes < as \u003c, so no text of the system can close the script.
	if err := enc.Encode(map[string]any{"m": b.Manifest, "r": b.Records, "c": captures, "s": served}); err != nil {
		return nil, fmt.Errorf("guide: %w", err)
	}
	out := page
	if served {
		out = strings.Replace(out, "default-src 'none';", "default-src 'none'; connect-src 'self';", 1)
	}
	return []byte(strings.Replace(out, "__DATA__", data.String(), 1)), nil
}
