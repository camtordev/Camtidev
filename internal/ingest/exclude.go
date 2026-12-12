package ingest

import (
	"path"
	"strings"
)

// envExample is the only .env file that reaches the copy (CA-ING-01.2).
const envExample = ".env.example"

// Excluded reports whether the slash-separated repository path must not reach the copy: any path
// with a component named .env or .env.* other than .env.example (CA-ING-01.2). Matching every
// component also keeps out a directory named .env, such as a Python virtualenv.
func Excluded(rel string) bool {
	for _, part := range strings.Split(path.Clean(rel), "/") {
		if part == envExample {
			continue
		}
		if part == ".env" || strings.HasPrefix(part, ".env.") {
			return true
		}
	}
	return false
}
