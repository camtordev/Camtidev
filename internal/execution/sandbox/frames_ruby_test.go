package sandbox

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

// The long traces of Ruby do not hide the line that says what failed (rails-base-app).
func TestShortTracesOfRuby(t *testing.T) {
	const at = "app-1  | 2026-12-24T23:37:57.817078406Z "
	log := at + "bundler: failed to load command: bin/rails (bin/rails)\n" +
		at + "/usr/local/gems/git_version.rb:14:in ``': No such file or directory - git (Errno::ENOENT)\n" +
		strings.Repeat(at+"\tfrom /usr/local/bundle/gems/x.rb:12:in `<main>'\n", 40) +
		strings.Repeat(at+"\tfrom <internal:/mise/rubygems/kernel_require.rb>:37:in `require'\n", 40) +
		at + "\tfrom bin/rails:6:in `<main>'\n"
	short := shortTraces(log)
	assert.Contains(t, short, "No such file or directory - git")
	assert.Equal(t, keptFrames, strings.Count(short, "\tfrom "))
}
