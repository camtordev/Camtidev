package live

import (
	"regexp"
	"strings"
)

var (
	titleParts = regexp.MustCompile(`\s+[-–—|·:]\s+`)
	hasDigit   = regexp.MustCompile(`\d`)
)

// ownTitle leaves out of a title what the code does not have, such as the name of a person in "Ana Rojas - Shop": it
// may be data, also in a screen that is the same for everybody, as the profile.
func (v *visitor) ownTitle(title string) string {
	if v.opt.Fixed == nil || v.fixed(title) {
		return title
	}
	var kept []string
	for _, p := range titleParts.Split(title, -1) {
		if v.fixed(p) {
			kept = append(kept, p)
		}
	}
	return strings.Join(kept, " - ")
}

// changes reports whether the name of a button is one of this moment and not of the system: it has a number, as a date
// or a counter, and the code does not have it.
func (v *visitor) changes(name string) bool {
	return v.opt.Fixed != nil && hasDigit.MatchString(name) && !v.fixed(name)
}
