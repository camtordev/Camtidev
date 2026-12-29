package sandbox

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf16"
)

// Var is one variable of a dotenv file, in file order.
type Var struct {
	Key   string
	Value string
	// Optional is set on a variable that the code reads and can do without: with no value it is not reported.
	Optional bool
	// Address is set on a variable, other than DATABASE_URL, that the project declares as the address of its database.
	Address bool
	// Part is the part of the address of the database that the project takes from it: NAME, USER, PASSWORD, HOST or
	// PORT.
	Part string
}

var dotenvLine = regexp.MustCompile(`^\s*(?:export\s+)?([A-Za-z_][A-Za-z0-9_]*)\s*=\s*(.*)$`)

var interpolation = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)\}`)

// placeholder is a value that only says what goes there, such as <API_KEY> or [your database name].
var placeholder = regexp.MustCompile(`^<[^<>]*>$|^\[[A-Za-z][^\[\]"',]* [^\[\]"',]*\]$`)

// variableName matches the name of a variable in an example written as JSON.
var variableName = regexp.MustCompile(`^[A-Z][A-Z0-9_]*$`)

// parseExample reads an example environment in the format that its name says.
func parseExample(name string, data []byte) []Var {
	data = plainText(data)
	if strings.EqualFold(filepath.Ext(name), ".json") {
		return parseJSONExample(data)
	}
	return ParseDotenv(data)
}

// plainText returns a text in UTF-8 without the mark at its start. PowerShell writes the files that are made with ">"
// in UTF-16, where no variable was found (Gas-Agency-System).
func plainText(data []byte) []byte {
	var order binary.ByteOrder
	switch {
	case bytes.HasPrefix(data, []byte{0xff, 0xfe}):
		order = binary.LittleEndian
	case bytes.HasPrefix(data, []byte{0xfe, 0xff}):
		order = binary.BigEndian
	default:
		return bytes.TrimPrefix(data, []byte("\ufeff"))
	}
	units := make([]uint16, 0, len(data)/2)
	for i := 2; i+1 < len(data); i += 2 {
		units = append(units, order.Uint16(data[i:]))
	}
	return []byte(string(utf16.Decode(units)))
}

// parseJSONExample reads the variables of an object of texts and numbers; any other content is ignored.
func parseJSONExample(data []byte) []Var {
	var values map[string]any
	if json.Unmarshal(data, &values) != nil {
		return nil
	}
	var vars []Var
	for _, k := range slices.Sorted(maps.Keys(values)) {
		switch v := values[k].(type) {
		case string, float64, bool:
			text := fmt.Sprint(v)
			if placeholder.MatchString(text) {
				text = ""
			}
			if variableName.MatchString(k) {
				vars = append(vars, Var{Key: k, Value: text})
			}
		}
	}
	return vars
}

// ParseDotenv reads a .env.example file: KEY=VALUE lines, optional quotes, comments and ${VAR}
// references to earlier variables. Commented-out variables are ignored, and a value such as <API_KEY> is none.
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
		if placeholder.MatchString(value) {
			value = ""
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
