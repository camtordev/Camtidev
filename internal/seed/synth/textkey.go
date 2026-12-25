package synth

import (
	"math"
	"regexp"
)

// minTextKey is the shortest text that holds a key which nobody has to read, as the ones of MongoDB.
const minTextKey = 24

// recordKey matches the name of a column with the key of a record, and not a word that somebody chose, as a slug.
var recordKey = regexp.MustCompile(`(?i)^(?:\w+_)?(?:uu)?id$`)

// isTextKey reports whether c is the text that names a row and that the application makes up, as the uuid() and cuid()
// of Prisma. With words the addresses of the records looked like pages: /appointment/montaña (PhoneCareHub).
func isTextKey(t *Table, c Column) bool {
	return len(t.PK) == 1 && t.PK[0] == c.Name && isText(c) && len(c.Enum) == 0 && recordKey.MatchString(c.Name) &&
		(c.Len == 0 || c.Len >= minTextKey) && !isUUIDText(c)
}

// textKeyLen is how much of a UUID fits in a key.
func textKeyLen(c Column) int {
	if c.Len == 0 {
		return math.MaxInt
	}
	return c.Len
}
