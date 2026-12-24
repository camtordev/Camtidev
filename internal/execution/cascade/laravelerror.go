package cascade

import (
	"regexp"
	"strings"
)

var (
	// logPrefix is what docker compose writes before each line of a log.
	logPrefix = regexp.MustCompile(`^\S+\s+\| (\d{4}-\d\d-\d\dT\S+ ?)?`)
	// thrownAt is the line of Laravel, after the message of an exception, with the place that threw it.
	thrownAt = regexp.MustCompile(`^at \S+:\d+$`)
)

// LaravelMessage returns the message of the last exception that a command of Laravel printed, or "". Its output goes
// on with a piece of the source and the trace, so neither the last line nor one that says "error" explains anything.
func LaravelMessage(out string) string {
	lines := strings.Split(out, "\n")
	for i := range lines {
		lines[i] = strings.TrimSpace(logPrefix.ReplaceAllString(lines[i], ""))
	}
	for i := len(lines) - 1; i >= 0; i-- {
		if !thrownAt.MatchString(lines[i]) {
			continue
		}
		end := i
		for end > 0 && lines[end-1] == "" {
			end--
		}
		start := end
		for start > 0 && lines[start-1] != "" {
			start--
		}
		return strings.Join(lines[start:end], " ")
	}
	return ""
}
