package ingest

import (
	"path"
	"slices"
	"strings"
)

// envExamples are the only .env files that reach the copy (CA-ING-01.2, D-20): the example that the author publishes,
// under its usual names.
var envExamples = []string{".env.example", ".env.sample", ".env.dist", ".env.template"}

// Excluded reports whether the slash-separated repository path must not reach the copy: any path
// with a component named .env or .env.* other than envExamples (CA-ING-01.2). Matching every
// component also keeps out a directory named .env, such as a Python virtualenv.
func Excluded(rel string) bool {
	for _, part := range strings.Split(path.Clean(rel), "/") {
		if slices.Contains(envExamples, part) {
			continue
		}
		if part == ".env" || strings.HasPrefix(part, ".env.") {
			return true
		}
	}
	return false
}
