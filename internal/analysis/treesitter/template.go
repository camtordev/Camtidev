package treesitter

import (
	"regexp"
	"strings"
)

var hole = regexp.MustCompile(`\{([^{}|]+)((?:\|[^{}|]+)*)\}`)

// render fills the holes of a template, "{variable|filter|filter}", with the variables. It reports false when a
// variable has no value, and the fact that uses it is not produced.
func render(tpl string, vars map[string]string, maps map[string]map[string]string) (string, bool) {
	ok := true
	out := hole.ReplaceAllStringFunc(tpl, func(h string) string {
		m := hole.FindStringSubmatch(h)
		value, found := vars[m[1]]
		if !found {
			ok = false
			return ""
		}
		for _, f := range strings.Split(strings.TrimPrefix(m[2], "|"), "|") {
			if f != "" {
				value = filter(value, f, maps)
			}
		}
		return value
	})
	return out, ok
}

// filter applies one filter: upper, lower, trim, unquote, kind (before the first ':'), params (after it) and
// map:<table> (a table of the adapter).
func filter(v, name string, maps map[string]map[string]string) string {
	switch {
	case name == "upper":
		return strings.ToUpper(v)
	case name == "lower":
		return strings.ToLower(v)
	case name == "trim":
		return strings.TrimSpace(v)
	case name == "unquote":
		return strings.Trim(strings.TrimSpace(v), "\"'`")
	case name == "kind":
		kind, _, _ := strings.Cut(v, ":")
		return kind
	case name == "params":
		_, params, _ := strings.Cut(v, ":")
		return params
	case strings.HasPrefix(name, "map:"):
		table := maps[strings.TrimPrefix(name, "map:")]
		if mapped, ok := table[v]; ok {
			return mapped
		}
		if fallback, ok := table["*"]; ok {
			return fallback
		}
		return v
	}
	return v
}
