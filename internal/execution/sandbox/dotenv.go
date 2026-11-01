package sandbox

import (
	"bufio"
	"bytes"
	"regexp"
	"strings"
)

// Var is one variable of a dotenv file, in file order.
type Var struct {
	Key   string
	Value string
}

var dotenvLine = regexp.MustCompile(`^\s*(?:export\s+)?([A-Za-z_][A-Za-z0-9_]*)\s*=\s*(.*)$`)

var interpolation = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)\}`)

// ParseDotenv reads a .env.example file: KEY=VALUE lines, optional quotes, comments and ${VAR}
// references to earlier variables. Commented-out variables are ignored.
func ParseDotenv(data []byte) []Var {
	var vars []Var
	seen := map[string]string{}
	sc := bufio.NewScanner(bytes.NewReader(data))
	for sc.Scan() {
		m := dotenvLine.FindStringSubmatch(sc.Text())
		if m == nil {
			continue
		}
		value, quoted := unquote(m[2])
		if quoted != '\'' {
			value = interpolation.ReplaceAllStringFunc(value, func(ref string) string {
				return seen[interpolation.FindStringSubmatch(ref)[1]]
			})
		}
		seen[m[1]] = value
		vars = append(vars, Var{Key: m[1], Value: value})
	}
	return vars
}

// unquote strips the quotes of a value, or the trailing comment of an unquoted one, and returns
// the quote used (0 when none).
func unquote(raw string) (string, byte) {
	raw = strings.TrimSpace(raw)
	if len(raw) >= 2 && (raw[0] == '"' || raw[0] == '\'') {
		if end := strings.IndexByte(raw[1:], raw[0]); end >= 0 {
			return raw[1 : end+1], raw[0]
		}
	}
	if i := strings.Index(raw, " #"); i >= 0 {
		raw = raw[:i]
	}
	return strings.TrimSpace(raw), 0
}
