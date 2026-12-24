package treesitter

import (
	"regexp"
	"strconv"
	"strings"
)

var hole = regexp.MustCompile(`\{([^{}|]+)((?:\|[^{}|]+)*)\}`)

// render fills the holes of a template, "{variable|filter|filter}", with the variables. It reports false when a
// variable has no value or a filter rejects it, and the fact that uses it is not produced.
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
			if f == "" {
				continue
			}
			var kept bool
			if value, kept = filter(value, f, maps); !kept {
				ok = false
				return ""
			}
		}
		return value
	})
	return out, ok
}

// filter applies one filter and reports whether the value is still usable: upper, lower, trim, unquote, kind
// (before the first ':'), params (after it), last (the last item of a comma list), list (a literal list of the
// source as a comma list), filled (rejects the empty text), or one with an argument (see filterWith).
func filter(v, name string, maps map[string]map[string]string) (string, bool) {
	if op, arg, ok := strings.Cut(name, ":"); ok {
		return filterWith(v, op, arg, maps)
	}
	switch name {
	case "upper":
		return strings.ToUpper(v), true
	case "lower":
		return strings.ToLower(v), true
	case "trim":
		return strings.TrimSpace(v), true
	case "unquote":
		return strings.Trim(strings.TrimSpace(v), "\"'`"), true
	case "kind":
		kind, _, _ := strings.Cut(v, ":")
		return kind, true
	case "params":
		_, params, _ := strings.Cut(v, ":")
		return params, true
	case "last":
		return strings.TrimSpace(v[strings.LastIndex(v, ",")+1:]), true
	case "list":
		return literals(v)
	case "filled":
		return v, v != ""
	}
	return v, true
}

// filterWith applies a filter with an argument: map:<table> (a table of the adapter), head:<n> (the first n items
// of a comma list) and times:<n> (a whole number multiplied by n; other values are rejected).
func filterWith(v, op, arg string, maps map[string]map[string]string) (string, bool) {
	switch op {
	case "map":
		return translate(v, maps[arg])
	case "head":
		n, err := strconv.Atoi(arg)
		items := strings.Split(v, ",")
		if err != nil || n < 0 {
			return "", false
		}
		return strings.TrimRight(strings.Join(items[:min(n, len(items))], ","), ", "), true
	case "times":
		n, err := strconv.Atoi(arg)
		value, verr := strconv.Atoi(strings.TrimSpace(v))
		return strconv.Itoa(value * n), err == nil && verr == nil
	}
	return v, true
}

// translate looks a name up in a table, with "*" as the fallback. An empty translation rejects the name.
func translate(v string, table map[string]string) (string, bool) {
	if mapped, ok := table[v]; ok {
		return mapped, mapped != ""
	}
	if fallback, ok := table["*"]; ok {
		return fallback, fallback != ""
	}
	return v, true
}

// literal is one item of a list: a quoted text without commas or escapes, or a number.
var literal = regexp.MustCompile(`^(?:'([^',\\]*)'|"([^",\\$]*)"|(-?\d+(?:\.\d+)?))$`)

// literals turns the source of a list, such as (['a', 'b']) or ('a', 'b'), into "a,b". It rejects a list with an
// item that is not a literal: part of a closed set of values would be a wrong set.
func literals(source string) (string, bool) {
	inner := strings.TrimSpace(source)
	for _, pair := range []string{"()", "[]"} {
		if strings.HasPrefix(inner, pair[:1]) && strings.HasSuffix(inner, pair[1:]) {
			inner = strings.TrimSpace(inner[1 : len(inner)-1])
		}
	}
	var items []string
	for _, item := range strings.Split(strings.TrimSuffix(inner, ","), ",") {
		m := literal.FindStringSubmatch(strings.TrimSpace(item))
		if m == nil {
			return "", false
		}
		items = append(items, m[1]+m[2]+m[3])
	}
	return strings.Join(items, ","), true
}
