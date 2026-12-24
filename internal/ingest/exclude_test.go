package ingest

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// CA-ING-01.2 with D-20: the examples reach the copy under their exact names; anything that may have a secret does not.
func TestING01_2_ExamplesByAnyName(t *testing.T) {
	for _, name := range []string{".env.example", ".env.sample", ".env.dist", "api/.env.template"} {
		assert.False(t, Excluded(name), name)
	}
	for _, name := range []string{".env", ".env.local", ".env.production", ".env.sample.local", ".env.sample.bak",
		".env/.env.sample", "api/.env.dist2"} {
		assert.True(t, Excluded(name), name)
	}
}
