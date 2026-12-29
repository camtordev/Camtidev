package sandbox

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestEJE02_CauseOfALongFailure(t *testing.T) {
	trace := strings.Repeat("#36 29.18 /usr/local/bundle/gems/x.rb:103:in `y'\n", 400)
	out := "#12 use HTTPS mirrors\n#36 1.0 compiling\n#36 29.18 rake aborted!\n#36 29.18 LoadError: libsodium.so\n" +
		trace + "#36 ERROR: process \"x\" did not complete\n"
	got := excerpt(out)
	assert.True(t, strings.HasPrefix(got, "#36 29.18 rake aborted!\n#36 29.18 LoadError: libsodium.so\n"))
	assert.Contains(t, got, "#36 ERROR: process")
	assert.Less(t, len(got), logSize+200)
	assert.Equal(t, "short", excerpt("short"))
}
