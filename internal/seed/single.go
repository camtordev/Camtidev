package seed

import (
	"regexp"
	"slices"
	"strings"
)

// Some tables have at most one row for each user and no rule of the database says it: only the code does, when it asks
// for the one of a user. A second row breaks every page that does it.

var (
	// oneInDjango matches Wishlist.objects.get_or_create(user=...) and get_object_or_404(Profile, user=...), when the
	// user is all that they ask for.
	oneInDjango = regexp.MustCompile(`\b([A-Z]\w*)\.objects\.(?:get|get_or_create|update_or_create)\(\s*` + oneOwner +
		`|get_object_or_404\(\s*([A-Z]\w*)\s*,\s*` + oneOwner)
	oneInLaravel = regexp.MustCompile(`\bhasOne\(\s*\\?(?:\w+\\)*(\w+)::class`)
	oneInRails   = regexp.MustCompile(`(?m)^\s*has_one\s+:(\w+)`)
)

// oneOwner is a filter with only the owner of the row.
const oneOwner = `(?:user|owner|customer|client|account|member|student|author)\s*=\s*[\w.]+\s*(?:\)|,\s*defaults\s*=)`

// singles returns the names of the models with one row for each user, as the code at dir says, in lower case and
// without separators.
func singles(dir string) []string {
	var names []string
	eachSource(dir, func(ext string, read func() []byte) {
		re := map[string]*regexp.Regexp{".py": oneInDjango, ".php": oneInLaravel, ".rb": oneInRails}[ext]
		if re == nil {
			return
		}
		for _, m := range re.FindAllStringSubmatch(string(read()), -1) {
			if name := plainName(strings.Join(m[1:], "")); !slices.Contains(names, name) {
				names = append(names, name)
			}
		}
	})
	slices.Sort(names)
	return names
}

// singleTable returns whether a table is the one of a model with one row for each user. The table of a model is its
// name, in the plural or after the one of its application.
func singleTable(dir string) func(table string) bool {
	names := singles(dir)
	return func(table string) bool {
		_, own, _ := strings.Cut(table, "_")
		for _, t := range []string{table, own} {
			t = plainName(t)
			if t != "" && slices.ContainsFunc([]string{t, strings.TrimSuffix(t, "s"), strings.TrimSuffix(t, "es"),
				strings.TrimSuffix(t, "ies") + "y"}, func(n string) bool { return slices.Contains(names, n) }) {
				return true
			}
		}
		return false
	}
}

func plainName(s string) string { return strings.ToLower(strings.ReplaceAll(s, "_", "")) }
