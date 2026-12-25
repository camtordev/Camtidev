package synth

import (
	"regexp"
	"strings"
)

// flagOff matches the columns that take something away from the visitors when they are true, up to the whole site:
// under_maintenance in tech-blog. flagOn matches the ones that show it.
var (
	flagOff = regexp.MustCompile(`(^|_)(un|not?_)(published|available|verified|approved|visible|active|enabled|` +
		`disponible|publicad[oa]|activ[oa]|habilitad[oa]|aprobad[oa])|` +
		`maintenance|mantenimiento|disabled|inactive|banned|blocked|locked|deleted|removed|` +
		`suspended|archived|expired|hidden|trash|bloquead[oa]|eliminad[oa]|borrad[oa]|ocult[oa]`)
	flagOn = regexp.MustCompile(`published|publicad[oa]|(^|_)active$|(^|_)activ[oa]$|enabled|habilitad[oa]|visible|` +
		`approved|aprobad[oa]|verified|available|disponible`)
)

// flagEnd matches the end of a name that only says yes or no: available_seats is a number.
var flagEnd = regexp.MustCompile(`(maintenance|mantenimiento|trash|active|visible|disponible|[a-z]ed|hidden|` +
	`available|[a-z][ao])$`)

// mostly is the part of the rows, one less than this of them, where a column of flagOn is true.
const mostly = 5

// flag draws a yes or a no. What the visitors would stop seeing is never lost, and what lets them see it is true in
// most rows, so that the lists have both kinds.
func flag(g *gen, c Column) any {
	n := g.f.IntN(2 * mostly)
	switch name := strings.ToLower(c.Name); {
	case flagOff.MatchString(name):
		return false
	case flagOn.MatchString(name):
		return n%mostly > 0
	}
	return n%2 == 1
}

// isYesNo reports whether a column says yes or no, by its type or, for the number where MySQL keeps it, by its name in
// lower case.
func isYesNo(c Column, name string) bool {
	return strings.Contains(c.Type, "bool") || c.Type == "bit" || c.Type == "tinyint" && c.Len == 0 &&
		(strings.HasPrefix(name, "is_") || flagEnd.MatchString(name) &&
			(flagOff.MatchString(name) || flagOn.MatchString(name)))
}
