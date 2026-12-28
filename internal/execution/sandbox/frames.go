package sandbox

import (
	"regexp"
	"strings"
)

// stackFrame matches a line of a stack trace of PHP ("#12 /app/..."), Java or Node ("at x.y(...)") or Ruby
// ("from /app/x.rb:3:in `y'"), after the prefix of docker compose.
var stackFrame = regexp.MustCompile(`^(?:\S+\s+\| )?(?:\d{4}-\d\d-\d\dT\S+ )?\s*` +
	`(?:#\d+ |at \S+.*[(:].*\d+\)?|\.\.\. \d+ |` +
	"(?:from )?(?:/|<internal:|bin/)[^:]*(?::[^:]*)?:\\d+:in [`'][^:]*$)")

// keptFrames is how many frames of a trace are enough to know where it comes from.
const keptFrames = 3

// libraryFrame matches a frame of a library, and ownFrame one of the project, which is at /app in its container.
var (
	libraryFrame = regexp.MustCompile(`/(?:node_modules|vendor|\.venv|venv|site-packages|gems)/`)
	ownFrame     = regexp.MustCompile(`/app/[^\s:()]+`)
)

// shortTraces keeps the first frames of each stack trace of a log, and the first one of the project: a library often
// fails some calls away from the line that used it. A framework writes forty, and the end of the log had
// nothing else: the line that said what failed, just before, was lost.
func shortTraces(log string) string {
	var b strings.Builder
	frames, own := 0, false
	for line := range strings.Lines(log) {
		if !stackFrame.MatchString(line) {
			frames, own = 0, false
		} else {
			first := !own && ownFrame.MatchString(line) && !libraryFrame.MatchString(line)
			own = own || first
			if frames++; frames > keptFrames && !first {
				continue
			}
		}
		b.WriteString(line)
	}
	return b.String()
}
