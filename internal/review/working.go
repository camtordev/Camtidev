package review

import (
	"slices"
	"strings"

	"github.com/camtordev/bunji/internal/model"
)

// errorPrefix starts the predicate of a problem that the exploration saw on a screen: "error:<kind>".
const errorPrefix = "error:"

// minorErrors are the problems of a page that the server gave and the browser shows: a script that stopped, or a
// request that failed, such as an image. One that did not load, is blank or answered 5xx has another one.
var minorErrors = []string{"js_error", "failed_request"}

// working returns the screens with errors that work all the same: their only problems are minor, and somebody saw them
// with something to use. Hiding the home page of a shop for an error of its script took away the way to all the rest.
func working(m *model.Model) map[string]bool {
	screenOf := map[string]string{}
	for _, s := range m.States {
		screenOf[s.ID] = s.Screen
	}
	used := map[string]bool{}
	for _, e := range m.Elements {
		used[screenOf[e.State]] = true
	}
	out, major := map[string]bool{}, map[string]bool{}
	for _, f := range m.Facts {
		kind, ok := strings.CutPrefix(f.Predicate, errorPrefix)
		switch {
		case !ok:
		case slices.Contains(minorErrors, kind):
			out[f.Subject] = used[f.Subject]
		default:
			major[f.Subject] = true
		}
	}
	for id := range major {
		delete(out, id)
	}
	return out
}
