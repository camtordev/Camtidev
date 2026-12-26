package workbench_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/camtordev/bunji/internal/workbench"
)

// D-25: the line that says which check failed stays although it is in the middle of a long output, and a line of
// minified code does not fill the answer.
func TestDigestKeepsTheFailedCheck(t *testing.T) {
	fill := strings.Repeat("checking\n", 40)
	out := workbench.Digest(fill + "Writable storage ... FAILED\n" + fill + fill)
	assert.Contains(t, out, "Writable storage ... FAILED")

	out = workbench.Digest("PrismaClientKnownRequestError\n" + strings.Repeat("x", 13000))
	assert.Less(t, len(out), 1000)
}
