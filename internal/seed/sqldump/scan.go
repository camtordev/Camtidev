package sqldump

import (
	"regexp"
	"strings"
)

// statement is one statement of a file, without its delimiter.
type statement struct {
	// text is the statement as written, and code the same with the contents of the strings and the comments blanked:
	// both have the same length, so a position in one is the same place in the other.
	text, code string
	// client is true for a command of the client (USE, source, \connect), which ends with its line.
	client bool
	// data are the lines that follow a COPY ... FROM stdin of PostgreSQL.
	data string
}

// clientCommand matches the lines that the mysql client takes for itself, with or without a delimiter.
var clientCommand = regexp.MustCompile(`(?i)^(use|source|system|tee|notee|pager|nopager|connect|prompt|delimiter)\b`)

// copyStdin matches a COPY whose rows follow in the file.
var copyStdin = regexp.MustCompile(`(?i)^\s*COPY\b[^;]*\bFROM\s+STDIN\b`)

// scanner splits a file into statements as the client of the engine does.
type scanner struct {
	src   string
	mysql bool
	pos   int
	start int
	code  []byte
	// begun is true once the current statement has something other than spaces and comments.
	begun     bool
	delimiter string
	out       []statement
}

// scan returns the statements of src in the dialect of engine.
func scan(src, engine string) []statement {
	s := &scanner{src: src, mysql: engine == EngineMySQL, delimiter: ";"}
	for s.pos < len(s.src) {
		if !s.begun && !isSpace(s.src[s.pos]) && s.clientLine() {
			continue
		}
		s.step()
	}
	s.finish(0)
	return s.out
}

// step reads one token.
func (s *scanner) step() {
	rest := s.src[s.pos:]
	if strings.HasPrefix(rest, s.delimiter) {
		s.finish(len(s.delimiter))
	} else if !s.comment(rest) && !s.text(rest) {
		s.keep(1)
	}
}

// comment reads a comment, or the marks around code that only MySQL runs; it returns false when there is none.
func (s *scanner) comment(rest string) bool {
	switch {
	case strings.HasPrefix(rest, "--"), rest[0] == '#' && s.mysql:
		s.blank(lineEnd(rest))
	case strings.HasPrefix(rest, "/*!") && s.mysql:
		s.conditional(rest)
	case strings.HasPrefix(rest, "*/") && s.mysql:
		s.blank(2) // the end of a conditional comment, whose contents are code
	case strings.HasPrefix(rest, "/*"):
		s.blank(blockComment(rest))
	default:
		return false
	}
	return true
}

// text reads a string or a quoted name; it returns false when there is none.
func (s *scanner) text(rest string) bool {
	switch c := rest[0]; {
	case c == '\'', c == '"' && s.mysql:
		s.quoted(quotedEnd(rest, s.mysql || s.escapeString()))
	case c == '`' && s.mysql, c == '"':
		s.keep(quotedEnd(rest, false))
	case c == '$' && !s.mysql:
		s.dollar(rest)
	default:
		return false
	}
	return true
}

// keep copies n bytes to the code.
func (s *scanner) keep(n int) {
	s.code = append(s.code, s.src[s.pos:s.pos+n]...)
	s.begun = s.begun || n > 1 || !isSpace(s.src[s.pos])
	s.pos += n
}

// blank leaves n bytes out of the code.
func (s *scanner) blank(n int) {
	for range n {
		s.code = append(s.code, ' ')
	}
	s.pos += n
}

// quoted keeps the quotes of a string of n bytes and leaves out its contents.
func (s *scanner) quoted(n int) {
	s.keep(1)
	if n > 2 {
		s.blank(n - 2)
	}
	if n > 1 {
		s.keep(1)
	}
}

// escapeString reports whether the quote at the position opens a string with escapes: E'...'.
func (s *scanner) escapeString() bool {
	n := len(s.code)
	if n == 0 || s.code[n-1] != 'E' && s.code[n-1] != 'e' {
		return false
	}
	return n == 1 || !isWord(s.code[n-2])
}

// conditional skips the opening of a comment that MySQL runs: /*!40101 ... */.
func (s *scanner) conditional(rest string) {
	n := len("/*!")
	for n < len(rest) && rest[n] >= '0' && rest[n] <= '9' {
		n++
	}
	s.blank(n)
}

// dollar reads a string of PostgreSQL between two equal $tag$, such as the body of a function.
func (s *scanner) dollar(rest string) {
	tag := dollarTag.FindString(rest)
	if tag == "" {
		s.keep(1)
		return
	}
	end := strings.Index(rest[len(tag):], tag)
	if end < 0 {
		s.blank(len(rest))
		return
	}
	s.keep(len(tag))
	s.blank(end)
	s.keep(len(tag))
}

var dollarTag = regexp.MustCompile(`^\$([A-Za-z_]\w*)?\$`)

// clientLine reads a command of the client at the start of a statement; it returns false when there is none.
func (s *scanner) clientLine() bool {
	rest := s.src[s.pos:]
	line := rest[:lineEnd(rest)]
	if line[:1] != `\` && (!s.mysql || !clientCommand.MatchString(line)) {
		return false
	}
	n := len(line)
	word, arg, _ := strings.Cut(strings.TrimSpace(line), " ")
	if strings.EqualFold(word, "delimiter") {
		if arg = strings.TrimSpace(arg); arg != "" {
			s.delimiter = arg
		}
	} else if i := strings.Index(line, s.delimiter); i >= 0 {
		n = i + len(s.delimiter)
	}
	text := strings.TrimSuffix(line[:n], s.delimiter)
	s.out = append(s.out, statement{text: text, code: text, client: true})
	s.pos += n
	s.start, s.code, s.begun = s.pos, s.code[:0], false
	return true
}

// finish closes the current statement, which ends before a delimiter of n bytes.
func (s *scanner) finish(n int) {
	st := statement{text: s.src[s.start:s.pos], code: string(s.code)}
	s.pos += n
	if strings.TrimSpace(st.code) != "" {
		if !s.mysql && copyStdin.MatchString(st.code) {
			st.data = s.copyData()
		}
		s.out = append(s.out, st)
	}
	s.start, s.code, s.begun = s.pos, s.code[:0], false
}

// copyData reads the rows of a COPY, up to the line with \. that ends them.
func (s *scanner) copyData() string {
	rest := s.src[s.pos:]
	first := min(lineEnd(rest)+1, len(rest))
	rest = rest[first:]
	end := strings.Index("\n"+strings.ReplaceAll(rest, "\r", " "), "\n\\.")
	if end < 0 {
		s.pos = len(s.src)
		return rest
	}
	s.pos += first + end + len(`\.`)
	return rest[:end]
}

func lineEnd(s string) int {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return i
	}
	return len(s)
}

// blockComment returns the length of the comment at the start of s.
func blockComment(s string) int {
	if i := strings.Index(s, "*/"); i >= 0 {
		return i + 2
	}
	return len(s)
}

// quotedEnd returns the length of the quoted text at the start of s; a doubled quote is part of it.
func quotedEnd(s string, escapes bool) int {
	q := s[0]
	for i := 1; i < len(s); i++ {
		switch {
		case escapes && s[i] == '\\':
			i++
		case s[i] == q && i+1 < len(s) && s[i+1] == q:
			i++
		case s[i] == q:
			return i + 1
		}
	}
	return len(s)
}

func isSpace(c byte) bool { return c == ' ' || c == '\t' || c == '\n' || c == '\r' }

func isWord(c byte) bool {
	return c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}
