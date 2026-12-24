package synth

import (
	"regexp"
	"strings"
)

// Values draws single values with the rules and the words of the tables, for the databases that have none. The same
// seed and the same calls give the same values.
type Values struct{ g *gen }

// NewValues returns the values of a seed in a language ("en", "es").
func NewValues(seed int64, language string) *Values { return &Values{g: newGen(seed, language)} }

// Recognize returns the generator that the name of a field asks for, or false; name is in snake_case.
func Recognize(name string) (string, bool) {
	kind, _ := kindOf(Column{Name: name, Type: "text"})
	return kind, kind != "word"
}

// Draw returns a value of one of Generators; an unknown one gives a word.
func (v *Values) Draw(generator string) any { return v.g.byName(generator, Column{}) }

// IntN returns a number from 0 to n-1; n below 1 gives 0.
func (v *Values) IntN(n int) int {
	if n < 1 {
		return 0
	}
	return v.g.f.IntN(n)
}

// Hex returns n lowercase hexadecimal digits.
func (v *Values) Hex(n int) string {
	var b strings.Builder
	for range n {
		b.WriteByte("0123456789abcdef"[v.g.f.IntN(16)])
	}
	return b.String()
}

// Matching returns a text that matches re, or false when none was found.
func (v *Values) Matching(re *regexp.Regexp) (string, bool) {
	for range maxAttempts {
		if s := v.g.f.Regex(re.String()); re.MatchString(s) {
			return s, true
		}
	}
	return "", false
}
