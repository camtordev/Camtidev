package workbench

import (
	"regexp"
	"slices"
	"strings"
)

// How much of a log goes to the model.
const (
	tailLines  = 50
	causeLines = 12
	maxCauses  = 4
)

// The lines that say what failed, in the logs of the usual languages, and the ones that only fill them: the memory map
// that Ruby prints when it dies hid the error in every repair of todo-rails-angular.
var (
	causeLine = regexp.MustCompile(`(?i)\b(?:\w+(?:Error|Exception)\b|error:|fatal:|caused by:|panic:|cannot find|` +
		`not found|no such file|failed|failure|undefined (?:method|variable|index)|segmentation fault|npm err!|errno)`)
	fillLine = regexp.MustCompile(`^\s*(?:\S+\s+\|\s+)?(?:\S+Z\s+)?` +
		`(?:[0-9a-f]{8,}-[0-9a-f]{8,} [r-][w-]|\d+ /\S+\.(?:rb|so)$)`)
)

// Digest returns the parts of a log that say why something failed: its first causes with the lines that follow each
// one, and its end. The end alone is often the foot of a stack of calls.
func Digest(log string) string {
	lines := slices.DeleteFunc(strings.Split(strings.TrimRight(log, "\n"), "\n"), fillLine.MatchString)
	if len(lines) <= tailLines+causeLines {
		for i := range lines {
			lines[i] = short(lines[i])
		}
		return strings.Join(lines, "\n")
	}
	end := len(lines) - tailLines
	var b strings.Builder
	causes := 0
	for i := 0; i < end && causes < maxCauses; i++ {
		if !causeLine.MatchString(lines[i]) {
			continue
		}
		last := min(i+causeLines, end)
		for _, l := range lines[i:last] {
			b.WriteString(short(l) + "\n")
		}
		b.WriteString("...\n")
		causes++
		i = last
	}
	for _, l := range lines[end:] {
		b.WriteString(short(l) + "\n")
	}
	return b.String()
}

// Cause returns the first line of a log that says what failed, or its last one.
func Cause(log string) string {
	lines := strings.Split(strings.TrimSpace(log), "\n")
	if i := slices.IndexFunc(lines, causeLine.MatchString); i >= 0 {
		return short(strings.TrimSpace(lines[i]))
	}
	return short(strings.TrimSpace(lines[len(lines)-1]))
}
