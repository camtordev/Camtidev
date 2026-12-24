package cascade

import (
	"regexp"
	"strconv"
	"strings"
)

// version is a minor version, such as 8.3; any of its patches counts.
type version struct{ major, minor int }

// String returns "8.3".
func (v version) String() string { return strconv.Itoa(v.major) + "." + strconv.Itoa(v.minor) }

func (v version) compare(o version) int {
	if v.major != o.major {
		return v.major - o.major
	}
	return v.minor - o.minor
}

// comparator is one part of a Composer constraint: an operator and a version.
var comparator = regexp.MustCompile(`(\^|~|>=|<=|>|<|!=|=)?\s*v?(\d+)(?:\.(\d+|\*))?(?:\.(\d+|\*))?`)

// hyphenRange matches "8.1 - 8.3", from one version to the other.
var hyphenRange = regexp.MustCompile(`(\S+)\s+-\s+(\S+)`)

// satisfies reports whether a Composer constraint, such as "^8.1 || ~8.3.0", allows some patch of v.
func (v version) satisfies(constraint string) bool {
	for alternative := range strings.SplitSeq(strings.ReplaceAll(constraint, "||", "|"), "|") {
		if v.satisfiesAll(alternative) {
			return true
		}
	}
	return false
}

// satisfiesAll reports whether v meets every comparator of an alternative; "*" has none.
func (v version) satisfiesAll(alternative string) bool {
	for _, m := range comparator.FindAllStringSubmatch(hyphenRange.ReplaceAllString(alternative, ">=$1 <=$2"), -1) {
		if !v.meets(m[1], m[2], m[3], m[4]) {
			return false
		}
	}
	return true
}

func (v version) meets(operator, major, minor, patch string) bool {
	want := version{major: number(major), minor: number(minor)}
	switch operator {
	case "^":
		return v.major == want.major && v.compare(want) >= 0
	case "~": // ~8.3.0 stays in 8.3 and ~8.3 in 8
		if patch != "" {
			return v == want
		}
		return v.major == want.major && v.compare(want) >= 0
	case ">=", ">":
		return v.compare(want) >= 0
	case "<=":
		return v.compare(want) <= 0
	case "<":
		return v.compare(want) < 0 || (v == want && number(patch) > 0)
	case "!=":
		return true // it excludes a patch, not the minor version
	}
	if minor == "" || minor == "*" {
		return v.major == want.major
	}
	return v == want
}

func number(s string) int {
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0 // "*" or nothing
	}
	return n
}
