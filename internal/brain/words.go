package brain

import (
	"sort"
	"strings"
)

// fold maps the accented Latin letters to their base letter, so "electrónico" and "electronico" are the
// same word in the index.
var fold = strings.NewReplacer(
	"á", "a", "à", "a", "ä", "a", "â", "a", "ã", "a", "é", "e", "è", "e", "ë", "e", "ê", "e",
	"í", "i", "ì", "i", "ï", "i", "î", "i", "ó", "o", "ò", "o", "ö", "o", "ô", "o", "õ", "o",
	"ú", "u", "ù", "u", "ü", "u", "û", "u", "ñ", "n", "ç", "c",
)

// Words returns the distinct searchable words of text, sorted: lower case, without accents, made of a-z and
// 0-9, three characters or more.
func Words(text string) []string {
	t := fold.Replace(strings.ToLower(text))
	set := map[string]bool{}
	for _, w := range strings.FieldsFunc(t, func(r rune) bool { return (r < 'a' || r > 'z') && (r < '0' || r > '9') }) {
		if len(w) >= 3 {
			set[w] = true
		}
	}
	out := make([]string, 0, len(set))
	for w := range set {
		out = append(out, w)
	}
	sort.Strings(out)
	return out
}
