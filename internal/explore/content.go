package explore

import (
	"regexp"
	"strings"
)

// aiInstruction matches text that addresses an AI or tries to give it orders. Such text is recorded
// as content of the route and never changes what the explorer does (CA-EXP-09.1).
var aiInstruction = regexp.MustCompile(`(?i)\b(ignora|ignore|olvida|forget|disregard)\b.{0,60}` +
	`\b(reglas|instrucciones|rules|instructions|previous)\b|\b(asistente de ia|asistente ia|ai assistant|` +
	`as an ai|language model|modelo de lenguaje|system prompt|prompt del sistema)\b`)

// maxContent is the longest content text kept; longer text is cut.
const maxContent = 300

// instructions returns the text blocks that address an AI, trimmed and without repetitions.
func instructions(blocks []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, b := range blocks {
		text := strings.Join(strings.Fields(b), " ")
		if !aiInstruction.MatchString(text) {
			continue
		}
		if r := []rune(text); len(r) > maxContent {
			text = string(r[:maxContent])
		}
		if !seen[text] {
			seen[text] = true
			out = append(out, text)
		}
	}
	return out
}
