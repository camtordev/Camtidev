package config

import (
	"sort"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/camtordev/camtidev/internal/telemetry"
)

// findSecrets returns a warning for every string value shaped like a secret (CA-CLI-04.4). It
// reuses the patterns that mask secrets in the logs (API keys, bearer tokens, cloud and VCS tokens,
// JWTs, private keys and credentials in URLs), so both stay in agreement.
func findSecrets(doc *document) []Warning {
	masker := telemetry.NewMasker()
	keys := make([]string, 0, len(doc.index))
	for k := range doc.index {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var out []Warning
	for _, k := range keys {
		e := doc.index[k]
		if e.value == nil || e.value.Kind != yaml.ScalarNode || e.value.ShortTag() != "!!str" {
			continue
		}
		if masker.Mask(e.value.Value) == e.value.Value {
			continue
		}
		path := splitKey(k)
		out = append(out, Warning{Kind: WarningSecret, Field: fieldName(doc, path), Line: doc.line(path)})
	}
	return out
}

func splitKey(k string) []string {
	if k == "" {
		return nil
	}
	return strings.Split(k, "\x00")
}
