package codemap

import (
	"regexp"
	"strings"
)

// style tells how a language writes its comments.
type style struct{ line, hash, block, regex, triple, markup bool }

func styleOf(ext string) style {
	switch ext {
	case ".py":
		return style{hash: true, triple: true}
	case ".prisma":
		return style{line: true}
	case ".rb":
		return style{hash: true}
	case ".php":
		return style{line: true, hash: true, block: true}
	case ".js", ".jsx", ".ts", ".tsx", ".mjs", ".cjs":
		return style{line: true, block: true, regex: true}
	case ".java", ".kt", ".go":
		return style{line: true, block: true}
	}
	return style{markup: true}
}

var markupComment = regexp.MustCompile(`(?s)<!--.*?-->|\{#.*?#\}|\{\{!--.*?--\}\}|\{\{--.*?--\}\}|<%#.*?%>|` +
	`\{%\s*comment\s*%\}.*?\{%\s*endcomment\s*%\}`)

// blank replaces the comments with spaces and keeps every line break.
func blank(s, ext string) string {
	if strings.HasSuffix(ext, ".php") && !strings.Contains(s, "<?php") {
		return s
	}
	st := styleOf(ext)
	if st.markup {
		return markupComment.ReplaceAllStringFunc(s, spaces)
	}
	var out strings.Builder
	out.Grow(len(s))
	for i := 0; i < len(s); {
		if n := commentAt(s, i, st); n > 0 {
			out.WriteString(spaces(s[i : i+n]))
			i += n
			continue
		}
		n := 1
		if quoteAt(s, i) {
			n = stringLen(s, i)
		} else if st.regex && s[i] == '/' && regexAllowed(s, i) {
			n = regexLen(s, i)
		}
		out.WriteString(s[i : i+n])
		i += n
	}
	return out.String()
}

func spaces(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '\n' {
			return r
		}
		return ' '
	}, strings.ToValidUTF8(asciiOnly(s), " "))
}

// asciiOnly puts one byte for each byte, so that blanking a comment never moves an offset.
func asciiOnly(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 0x80 {
			b[i] = ' '
		}
	}
	return string(b)
}

func commentAt(s string, i int, st style) int {
	rest := s[i:]
	switch {
	case st.block && strings.HasPrefix(rest, "/*"):
		if j := strings.Index(rest[2:], "*/"); j >= 0 {
			return j + 4
		}
		return len(rest)
	case st.line && strings.HasPrefix(rest, "//"), st.hash && rest[0] == '#' && !strings.HasPrefix(rest, "#["):
		if j := strings.IndexByte(rest, '\n'); j >= 0 {
			return j
		}
		return len(rest)
	case st.triple && (strings.HasPrefix(rest, `"""`) || strings.HasPrefix(rest, "'''")) && lineIsBlank(s[:i]):
		return stringLen(s, i)
	}
	return 0
}

func lineIsBlank(before string) bool {
	return strings.TrimSpace(before[strings.LastIndexByte(before, '\n')+1:]) == ""
}

func quoteAt(s string, i int) bool { return s[i] == '\'' || s[i] == '"' || s[i] == '`' }

// stringLen is the length of the string literal that starts at i, with its quotes.
func stringLen(s string, i int) int {
	q := s[i : i+1]
	if t := strings.Repeat(q, 3); q != "`" && strings.HasPrefix(s[i:], t) {
		if j := strings.Index(s[i+3:], t); j >= 0 {
			return j + 6
		}
	}
	for j := i + 1; j < len(s); j++ {
		switch {
		case s[j] == '\\':
			j++
		case s[j] == q[0]:
			return j - i + 1
		case s[j] == '\n' && q == "'": // An apostrophe in a text is not a string.
			return 1
		}
	}
	return 1
}

func regexAllowed(s string, i int) bool {
	b := strings.TrimRight(s[:i], " \t\n")
	return b == "" || strings.ContainsRune("(,=:[!&|?{};", rune(b[len(b)-1])) || strings.HasSuffix(b, "return")
}

func regexLen(s string, i int) int {
	class := false
	for j := i + 1; j < len(s) && s[j] != '\n'; j++ {
		switch s[j] {
		case '\\':
			j++
		case '[':
			class = true
		case ']':
			class = false
		case '/':
			if !class {
				return j - i + 1
			}
		}
	}
	return 1
}

// maxSpan is the longest text between two brackets that is read. A file without its closing brackets would cost a
// reading of the whole file for each one that it opens.
const maxSpan = 1 << 17

// closing returns the offset of the bracket that closes the one at i, or -1.
func closing(s string, i int) int {
	depth := 0
	for j := i; j < min(len(s), i+maxSpan); j++ {
		switch s[j] {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
			if depth == 0 {
				return j
			}
		case '\'', '"', '`':
			j += stringLen(s, j) - 1
		case '/':
			j += patternLen(s, j) - 1
		}
	}
	return -1
}

// patternLen is the length of the regular expression that starts at i, or 1 when it is another thing. A quote or a
// bracket inside one, as in replace(/"/g, ”), opens nothing.
func patternLen(s string, i int) int {
	if i == 0 || i+1 >= len(s) || s[i+1] == '/' || s[i+1] == '*' {
		return 1
	}
	b := strings.TrimRight(s[max(0, i-20):i], " \t")
	if b == "" || !strings.ContainsRune("(,=:[!&|?", rune(b[len(b)-1])) {
		return 1
	}
	return max(1, regexLen(s, i))
}

// inside returns the text between the bracket at i and the one that closes it.
func inside(s string, i int) string {
	if i < 0 || i >= len(s) {
		return ""
	}
	if j := closing(s, i); j > i {
		return s[i+1 : j]
	}
	return ""
}

// split cuts s at the commas that are not inside brackets or strings.
func split(s string) []string { return splitAt(s, ',') }

func splitAt(s string, sep byte) []string {
	var out []string
	from := 0
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '(' || c == '[' || c == '{':
			j := closing(s, i)
			if j < 0 { // Without its closing bracket, the rest is one part.
				return append(out, strings.TrimSpace(s[from:]))
			}
			i = j
		case quoteAt(s, i):
			i += stringLen(s, i) - 1
		case c == sep:
			out = append(out, strings.TrimSpace(s[from:i]))
			from = i + 1
		}
	}
	if last := strings.TrimSpace(s[from:]); last != "" {
		out = append(out, last)
	}
	return out
}

var stringPrefix = regexp.MustCompile("^(?:[rubfRUBF]{1,2})?(['\"`])")

// str returns the value of a string literal; a text inside a translation call such as _("x") counts.
func str(s string) (string, bool) {
	s = strings.TrimSpace(s)
	if m := translation.FindStringIndex(s); m != nil && strings.HasSuffix(s, ")") {
		if a := split(inside(s, m[1]-1)); len(a) > 0 {
			return str(a[0])
		}
	}
	m := stringPrefix.FindStringSubmatchIndex(s)
	if m == nil {
		return "", false
	}
	q := m[2]
	n := stringLen(s, q)
	if n < 2 || q+n != len(s) {
		return "", false
	}
	v := s[q+1 : q+n-1]
	if n >= 6 && s[q] == s[q+1] {
		v = s[q+3 : q+n-3]
	}
	if q > 0 && strings.ContainsAny(s[:q], "rR") {
		return v, true
	}
	return unescape.Replace(v), true
}

var (
	translation = regexp.MustCompile(`^(?:_|__|_l|t|trans|gettext|gettext_lazy|ugettext_lazy|lazy_gettext|I18n\.t)\(`)
	unescape    = strings.NewReplacer(`\'`, `'`, `\"`, `"`, `\n`, " ", `\/`, "/")
	anyString   = regexp.MustCompile("'(?:[^'\\\\\n]|\\\\.)*'|\"(?:[^\"\\\\\n]|\\\\.)*\"|`[^`]*`")
)

// strs returns every string literal of s.
func strs(s string) []string {
	var out []string
	for _, m := range anyString.FindAllString(s, -1) {
		if v, ok := str(m); ok {
			out = append(out, v)
		}
	}
	return out
}

var keyword = regexp.MustCompile(`^['":]?([A-Za-z_][\w.\-*]*)['"]?\s*(?:=>|=|:)\s*`)

// named reads arguments such as a=1, a: 1 and 'a' => 1; what has no name goes to rest.
func named(args []string) (m map[string]string, rest []string) {
	m = map[string]string{}
	for _, a := range args {
		if k := keyword.FindStringSubmatchIndex(a); k != nil && !strings.HasPrefix(a[k[1]:], "=") {
			m[a[k[2]:k[3]]] = strings.TrimSpace(a[k[1]:])
		} else {
			rest = append(rest, a)
		}
	}
	return m, rest
}
