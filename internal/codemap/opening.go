package codemap

import (
	"regexp"
	"slices"
	"strings"
)

// drawnByClient are the readers whose screens the browser draws: to open one runs no function of the server, and what
// its code changes only happens when the user does something.
var drawnByClient = []string{"client router", "file routes"}

// Reads says, for each path that answers to GET, whether the code proves that opening it changes nothing: it shows a
// screen, and what runs before any form is sent writes nothing. A path that only redirects is not proven: it is what
// an order given with a link does, in whatever language it is named.
func (m *Map) Reads() map[string]bool {
	out := map[string]bool{}
	for _, r := range m.Routes {
		if r.Method != "" && r.Method != "GET" && !r.Page {
			continue
		}
		reads := r.Page && (slices.Contains(drawnByClient, r.stack) || onlyReads(opening(r.body)))
		if before, seen := out[r.Path]; seen {
			reads = reads && before // two functions answer the same path, and nobody knows which one
		}
		out[r.Path] = reads
	}
	return out
}

// ownOrder matches a call to a function of the project whose name says that it changes something: updateLastSeen().
var ownOrder = regexp.MustCompile(`(?i:\b(?:save|delete|remove|update|insert|mark|increment|decrement|approve|cancel|` +
	`restore|destroy|expire|archive))(?:[A-Z]|_)\w*\(`)

func onlyReads(body string) bool { return len(effects(body)) == 0 && !ownOrder.MatchString(body) }

var (
	// sentBlock matches the beginning of what only runs when a form is sent.
	sentBlock = regexp.MustCompile(`(?i)method\s*(?:===?)\s*['"]POST|['"]POST['"]\s*===?|validate_on_submit\(|` +
		`is_submitted\(|isset\(\s*\$_POST|!empty\(\s*\$_POST|\$_POST\b|isMethod\(\s*['"]post|is_post\b`)
	// openedBlock matches the beginning of what only runs when the screen is opened.
	openedBlock = regexp.MustCompile(
		`(?i)method\s*===?\s*['"]GET|method\s*!==?\s*['"]POST|not\s+\w*form\.validate_on_submit`)
	// sentMethod matches a method of a class that only answers to a form that is sent.
	sentMethod = regexp.MustCompile(`^\s*(?:async\s+)?def\s+(?:post|put|patch|delete|form_valid|form_invalid|` +
		`perform_\w+)\s*\(`)
	ifLine = regexp.MustCompile(`^\s*(?:\}\s*)?(?:el(?:se )?)?if\b`)
)

// opening returns the part of a function that runs when its path is opened, without what waits for a form.
func opening(body string) string {
	lines := strings.Split(body, "\n")
	var out []string
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		sent := sentMethod.MatchString(line) || ifLine.MatchString(line) && sentBlock.MatchString(line) &&
			!openedBlock.MatchString(line)
		if sent {
			i = blockEnd(lines, i) - 1
			continue
		}
		out = append(out, line)
		if ifLine.MatchString(line) && openedBlock.MatchString(line) {
			end := blockEnd(lines, i)
			block := strings.Join(lines[i:end], "\n")
			if strings.Contains(block, "return") || strings.Contains(block, "exit") {
				out = append(out, lines[i+1:end]...)
				break // what follows only runs for a form
			}
		}
	}
	return strings.Join(out, "\n")
}

// blockEnd returns the line after the block that begins in the line i: the one with less indentation in Python, and the
// one of its last brace in the others.
func blockEnd(lines []string, i int) int {
	if strings.HasSuffix(strings.TrimSpace(lines[i]), ":") {
		in := indent(lines[i])
		for j := i + 1; j < len(lines); j++ {
			if strings.TrimSpace(lines[j]) != "" && indent(lines[j]) <= in {
				return j
			}
		}
		return len(lines)
	}
	depth, opened := 0, false
	for j := i; j < len(lines); j++ {
		from := lines[j]
		if j == i { // a brace before the condition closes the block of before
			from = from[strings.Index(strings.ToLower(from), "if")+2:]
		}
		depth += strings.Count(from, "{") - strings.Count(from, "}")
		opened = opened || strings.Contains(from, "{")
		if opened && depth <= 0 {
			return j + 1
		}
		if !opened && j > i {
			return j + 1 // a single order without braces
		}
	}
	return len(lines)
}

func indent(line string) int { return len(line) - len(strings.TrimLeft(line, " \t")) }
