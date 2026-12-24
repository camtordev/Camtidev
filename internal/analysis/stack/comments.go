package stack

import (
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/camtordev/bunji/internal/analysis"
)

var (
	xmlComment = regexp.MustCompile(`(?s)<!--.*?-->`)
	// hashLine matches a line that only has a comment, and hashEnd also the comment after a value.
	hashLine = regexp.MustCompile(`(?m)^[ \t]*[#!].*$`)
	hashEnd  = regexp.MustCompile(`(?m)(^|[ \t])#.*$`)
)

// slashCode are the extensions of the languages with the comments of C.
var slashCode = []string{".js", ".mjs", ".cjs", ".ts", ".jsx", ".tsx", ".java", ".kts", ".gradle", ".prisma", ".php"}

// code returns the text of a file without its comments: what the author turned off is not evidence of what the project
// uses. A file of a kind without known comments stays as it is.
func (s *scan) code(rel string) string {
	if text, ok := s.codes[rel]; ok {
		return text
	}
	text := withoutComments(rel, s.read(rel))
	if s.codes == nil {
		s.codes = map[string]string{}
	}
	s.codes[rel] = text
	return text
}

func withoutComments(rel string, data []byte) string {
	text, ext := string(data), path.Ext(rel)
	switch {
	case ext == ".xml":
		return xmlComment.ReplaceAllString(text, "")
	case ext == ".properties" || analysis.IsEnvExample(rel):
		return hashLine.ReplaceAllString(text, "")
	case ext == ".yml" || ext == ".yaml" || ext == ".toml" || ext == ".txt" || path.Base(rel) == "Pipfile":
		return hashEnd.ReplaceAllString(text, "")
	case path.Base(rel) == "Gemfile":
		return hashLine.ReplaceAllString(text, "")
	case ext == ".py":
		return pythonBody(data)
	case slices.Contains(slashCode, ext):
		return withoutSlashComments(text, ext == ".php")
	}
	return text
}

// withoutSlashComments removes the comments "//" and "/* */", and with hash also "#", except inside a text. A quote
// that nothing closes, as the apostrophe of a page around the code, ends with its line.
func withoutSlashComments(text string, hash bool) string {
	var b strings.Builder
	b.Grow(len(text))
	for i := 0; i < len(text); {
		n, keep := token(text[i:], hash)
		if keep {
			b.WriteString(text[i : i+n])
		}
		i += n
	}
	return b.String()
}

// token returns the length of the comment, text or byte with which code starts, and whether it is not a comment.
func token(code string, hash bool) (int, bool) {
	switch c := code[0]; {
	case strings.HasPrefix(code, "//"), hash && c == '#' && !strings.HasPrefix(code, "#["):
		return until(code, "\n"), false
	case strings.HasPrefix(code, "/*"):
		if end := strings.Index(code[2:], "*/"); end >= 0 {
			return end + 4, false
		}
		return 1, true // a pattern of paths, as "app/*", and not a comment that never ends
	case c == '\'' || c == '"' || c == '`':
		return quoted(code), true
	}
	return 1, true
}

func until(text, end string) int {
	if i := strings.Index(text, end); i >= 0 {
		return i
	}
	return len(text)
}

// quoted returns the length of the text in quotes with which code starts.
func quoted(code string) int {
	for i := 1; i < len(code); i++ {
		switch code[i] {
		case '\\':
			i++
		case '\n':
			if code[0] != '`' {
				return i
			}
		case code[0]:
			return i + 1
		}
	}
	return len(code)
}
