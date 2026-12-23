package mount

import (
	"regexp"
	"strings"
)

// literal is a whole string literal of Python or JavaScript, with the optional prefix letters of Python (r'...').
var literal = regexp.MustCompile("^[rRbBuUfF]{0,2}(?:'([^']*)'|\"([^\"]*)\"|`([^`$]*)`)$")

// blankPython replaces the comments and the content of the triple-quoted strings (docstrings) with spaces, keeping
// every newline, so offsets and lines stay those of the file.
func blankPython(s string) string {
	b := []byte(s)
	for i := 0; i < len(b); i++ {
		switch c := b[i]; {
		case c == '#':
			i = blankUntil(b, i, "\n") - 1
		case (c == '"' || c == '\'') && strings.HasPrefix(s[i:], strings.Repeat(string(c), 3)):
			end := strings.Index(s[i+3:], strings.Repeat(string(c), 3))
			if end < 0 {
				end = len(s) - i - 3
			}
			blank(b, i+3, i+3+end)
			i += 3 + end + 2
		case c == '"' || c == '\'':
			i = skipString(s, i)
		}
	}
	return string(b)
}

// blankJS replaces the // and /* */ comments with spaces, keeping every newline.
func blankJS(s string) string {
	b := []byte(s)
	for i := 0; i < len(b); i++ {
		switch c := b[i]; {
		case c == '/' && i+1 < len(b) && b[i+1] == '/':
			i = blankUntil(b, i, "\n") - 1
		case c == '/' && i+1 < len(b) && b[i+1] == '*':
			i = blankUntil(b, i, "*/") + 1
		case c == '"' || c == '\'' || c == '`':
			i = skipString(s, i)
		}
	}
	return string(b)
}

// blankUntil blanks b from i up to the end marker, which it keeps unless it is "*/", and returns the index of
// the marker.
func blankUntil(b []byte, i int, end string) int {
	j := strings.Index(string(b[i:]), end)
	if j < 0 {
		j = len(b) - i
	}
	stop := i + j
	if end == "*/" && stop < len(b) {
		stop += len(end)
	}
	blank(b, i, stop)
	return i + j
}

func blank(b []byte, from, to int) {
	for k := from; k < to && k < len(b); k++ {
		if b[k] != '\n' {
			b[k] = ' '
		}
	}
}

// skipString returns the index of the quote that closes the string opened at i, or of the end of its line.
func skipString(s string, i int) int {
	q := s[i]
	for j := i + 1; j < len(s); j++ {
		switch {
		case s[j] == '\\':
			j++
		case s[j] == q:
			return j
		case s[j] == '\n' && q != '`':
			return j
		}
	}
	return len(s) - 1
}

// callArgs returns the text between the parenthesis at open and the one that closes it, and the index after
// it. ok is false when the call is not closed.
func callArgs(s string, open int) (args string, end int, ok bool) {
	depth := 0
	for i := open; i < len(s); i++ {
		switch s[i] {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
			if depth == 0 {
				return s[open+1 : i], i + 1, true
			}
		case '"', '\'', '`':
			i = skipString(s, i)
		}
	}
	return "", len(s), false
}

// splitArgs splits the arguments of a call at the commas outside brackets and strings, trimmed.
func splitArgs(s string) []string {
	var out []string
	depth, start := 0, 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
		case '"', '\'', '`':
			i = skipString(s, i)
		case ',':
			if depth == 0 {
				out = append(out, strings.TrimSpace(s[start:i]))
				start = i + 1
			}
		}
	}
	if last := strings.TrimSpace(s[start:]); last != "" {
		out = append(out, last)
	}
	return out
}

// stringValue returns the value of a whole string literal.
func stringValue(s string) (string, bool) {
	m := literal.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return "", false
	}
	return m[1] + m[2] + m[3], true
}

// keyword returns the string value of the keyword argument name (Python name=value or JavaScript name: value).
func keyword(args []string, name string) (string, bool) {
	for _, a := range args {
		k, v, ok := strings.Cut(a, "=")
		if !ok {
			k, v, ok = strings.Cut(a, ":")
		}
		if ok && strings.TrimSpace(k) == name {
			return stringValue(v)
		}
	}
	return "", false
}
