package sandbox

import (
	"regexp"
	"strings"
)

// logSize is how much of a log goes with a failure.
const logSize = 6000

var (
	// failedStep matches the step of a build that failed.
	failedStep = regexp.MustCompile(`(?m)^#(\d+) ERROR: `)
	// firstError matches a line that begins to tell of an error.
	firstError = regexp.MustCompile(`(?i)(?:^|[\s\[:])(?:[a-z:]*error|aborted!?|fatal|failed|cannot|could not)\b`)
)

// excerpt returns the part of the output of a build that tells why it failed: the end and, when the step that failed
// wrote more than that, also where its error begins. The trace of a program may be longer than any end that is kept,
// and the cause comes before it (workshops).
func excerpt(out string) string {
	m := failedStep.FindStringSubmatch(out)
	if len(out) <= logSize || m == nil {
		return tail(out, logSize)
	}
	end := tail(out, logSize/2)
	var step strings.Builder
	begun := false
	for line := range strings.Lines(out[:len(out)-len(end)]) {
		if !strings.HasPrefix(line, "#"+m[1]+" ") {
			continue
		}
		if begun = begun || firstError.MatchString(line); begun {
			step.WriteString(line)
		}
		if step.Len() > logSize/2 {
			break
		}
	}
	if step.Len() == 0 {
		return tail(out, logSize)
	}
	return step.String() + "[...]\n" + end
}
