package synth

import (
	"fmt"
	"regexp"
	"strings"
)

// typed are the types whose values have a form of their own, with the generator of each. A word in one of them made the
// database refuse the rows of the whole table (cptyres-system, with a column of the type YEAR).
var typed = map[string]string{
	"year": "year", "interval": "interval", "inet": "ip", "cidr": "network", "macaddr": "mac", "macaddr8": "mac",
	"point": "point", "xml": "xml", "int4range": "range", "int8range": "range", "numrange": "range",
}

// yearName matches a number that is a year.
var yearName = regexp.MustCompile(`(?i)(^|_)(year|anio|a[nñ]o)$`)

// typedOf returns the generator that the type of a column asks for, whatever its name, or "".
func typedOf(c Column) string {
	switch {
	case c.Type == "time" || strings.HasPrefix(c.Type, "time ") || c.Type == "timetz":
		return "time"
	case isInt(c.Type) && c.Type != "tinyint" && yearName.MatchString(c.Name):
		return "year"
	}
	return typed[c.Type]
}

// typedMakers draw the values of those types.
var typedMakers = map[string]valueFunc{
	"year":     func(g *gen, _ Column) any { return epoch.Year() - g.f.IntN(30) },
	"time":     func(g *gen, _ Column) any { return fmt.Sprintf("%02d:%02d:00", 8+g.f.IntN(12), 15*g.f.IntN(4)) },
	"interval": func(g *gen, _ Column) any { return fmt.Sprintf("%d days", 1+g.f.IntN(30)) },
	"network":  func(g *gen, _ Column) any { return fmt.Sprintf("10.%d.0.0/16", g.f.IntN(256)) },
	"mac": func(g *gen, _ Column) any {
		return fmt.Sprintf("02:00:00:%02x:%02x:%02x", g.f.IntN(256), g.f.IntN(256), g.f.IntN(256))
	},
	"point": func(g *gen, _ Column) any { return fmt.Sprintf("(%d,%d)", g.f.IntN(100), g.f.IntN(100)) },
	"xml":   func(*gen, Column) any { return "<x/>" },
	"range": func(g *gen, _ Column) any { return fmt.Sprintf("[%d,%d)", 1+g.f.IntN(10), 20+g.f.IntN(10)) },
}
