package chat

import "strings"

// fits reports whether a path is of a route such as /clients/{id}.
func fits(route, p string) bool {
	want, got := strings.Split(strings.TrimSuffix(route, "/"), "/"), strings.Split(strings.TrimSuffix(p, "/"), "/")
	if len(want) != len(got) {
		return false
	}
	for i := range want {
		if want[i] != got[i] && !strings.Contains(want[i], "{") {
			return false
		}
	}
	return true
}

func params(route string) int { return strings.Count(route, "{") }
