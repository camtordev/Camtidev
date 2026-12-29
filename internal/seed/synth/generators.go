package synth

import (
	"fmt"
	"math"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/brianvoe/gofakeit/v7"
)

// Generators are the names a column can be mapped to, also by the language model (closed set).
var Generators = []string{"email", "first_name", "last_name", "name", "username", "phone", "amount", "quantity",
	"address", "city", "country", "zip", "url", "slug", "title", "paragraph", "company", "word", "uuid", "date",
	"datetime", "bool", "int", "float", "ip", "password_hash"}

// nameRules map the name of a column to a generator; the first rule that matches wins.
var nameRules = []struct {
	re  *regexp.Regexp
	gen string
}{
	{regexp.MustCompile(`(^|_)json$`), "json"},
	{regexp.MustCompile(`email|correo`), "email"},
	{regexp.MustCompile(`password|passwd|hash|clave`), "password_hash"},
	{regexp.MustCompile(`first_?name|given_?name|^nombres?$`), "first_name"},
	{regexp.MustCompile(`last_?name|surname|apellido`), "last_name"},
	{regexp.MustCompile(`user_?name|^login$`), "username"},
	{regexp.MustCompile(`(^|_)name$|^nombre|full_?name`), "name"},
	{regexp.MustCompile(`phone|telefono|celular|mobile|whatsapp`), "phone"},
	{regexp.MustCompile(`amount|monto|price|precio|total|cost|balance|saldo|importe|salary|salario`), "amount"},
	{regexp.MustCompile(`quantity|cantidad|qty|stock`), "quantity"},
	{regexp.MustCompile(`address|direccion`), "address"},
	{regexp.MustCompile(`city|ciudad`), "city"},
	{regexp.MustCompile(`country|pais`), "country"},
	{regexp.MustCompile(`zip|postal`), "zip"},
	{regexp.MustCompile(`url|website|sitio|homepage|(^|_)(site|link)$`), "url"},
	{regexp.MustCompile(`slug`), "slug"},
	{regexp.MustCompile(`title|titulo|subject|asunto`), "title"},
	{regexp.MustCompile(`description|descripcion|body|content|contenido|notes?$|notas?$|comment|comentario|bio`),
		"paragraph"},
	{regexp.MustCompile(`company|empresa|organization`), "company"},
	{regexp.MustCompile(`(^|_)ip(_|$)`), "ip"},
}

// kindOf picks the generator of a column and says whether it was recognized by name or by a non text type.
func kindOf(c Column) (gen string, recognized bool) {
	n := strings.ToLower(c.Name)
	if g := momentOf(c); g != "" { // email_verified_at is a moment, not an address
		return g, true
	}
	if g := typedOf(c); g != "" {
		return g, true
	}
	for _, r := range nameRules {
		if r.re.MatchString(n) && accepts(c, r.gen) {
			return r.gen, true
		}
	}
	switch {
	case c.Type == "uuid" || isUUIDText(c):
		return "uuid", true
	case isYesNo(c, n):
		return "bool", true
	case isInt(c.Type):
		return "int", true
	case isFloat(c.Type):
		return "float", true
	case strings.Contains(c.Type, "json"):
		return "json", true
	}
	return "word", false
}

// accepts reports whether a column can hold what a generator chosen by its name gives: password_client, a number, is
// not a password.
func accepts(c Column, gen string) bool {
	number := isInt(c.Type) || isFloat(c.Type) || strings.Contains(c.Type, "bool") || c.Type == "bit"
	return !number || gen == "amount" || gen == "quantity" || gen == "zip"
}

// momentOf returns the generator of a column that only holds dates, or "".
func momentOf(c Column) string {
	switch {
	case strings.Contains(c.Type, "timestamp") || strings.Contains(c.Type, "datetime"):
		return "datetime"
	case c.Type == "date":
		return "date"
	}
	return ""
}

// hexUUID is the length of a UUID without hyphens, as Django keeps it where the database has no uuid type; with them it
// has 36 characters.
const hexUUID = 32

// isUUIDText reports whether c is a text of fixed length made for a UUID.
func isUUIDText(c Column) bool {
	return (c.Type == "char" || c.Type == "character") && (c.Len == hexUUID || c.Len == 36)
}

func isInt(t string) bool { return strings.Contains(t, "int") || t == "serial" }
func isFloat(t string) bool {
	return strings.Contains(t, "decimal") || strings.Contains(t, "numeric") || strings.Contains(t, "float") ||
		strings.Contains(t, "double") || t == "real" || t == "money"
}

// epoch is the fixed point dates are drawn around, so the same seed gives the same dates on any day.
var epoch = time.Date(2025, 6, 1, 12, 0, 0, 0, time.UTC)

// gen draws values with a seeded generator and the words of the language.
type gen struct {
	f    *gofakeit.Faker
	lang lang
}

func newGen(seed int64, language string) *gen {
	return &gen{f: gofakeit.New(uint64(seed)), lang: langFor(language)}
}

// goneAt matches the moments that say that a record is not there any more: Laravel and Rails show none that has one.
var goneAt = regexp.MustCompile(`(?i)(delete[ds]?|discarded|removed|destroyed|archived|banned|blocked|suspended|` +
	`disabled|deactivated|cancell?ed|locked|eliminad[oa]|borrad[oa])_?(at|on|en)$`)

func (g *gen) value(name string, c Column) any {
	if c.Nullable && goneAt.MatchString(c.Name) {
		return nil
	}
	if len(c.Enum) > 0 {
		return c.Enum[g.f.IntN(len(c.Enum))]
	}
	v := under(g.byName(name, c), c.Under)
	if s, ok := v.(string); ok && c.Len > 0 {
		return shorten(s, c.Len)
	}
	return within(v, c)
}

// within moves a number to the bounds of the checks of its column.
func within(v any, c Column) any {
	f, isFloat := v.(float64)
	i, isInt := v.(int)
	if isInt {
		f = float64(i)
	}
	if !isFloat && !isInt {
		return v
	}
	if c.Min != nil && f < *c.Min {
		f += *c.Min
	}
	if c.Max != nil && f > *c.Max {
		low := 0.0
		if c.Min != nil {
			low = *c.Min
		}
		f = low + math.Mod(f, *c.Max-low+1)
		f = min(f, *c.Max)
	}
	if isInt {
		return int(f)
	}
	return f
}

// under brings a number below limit, with room for the database to round it.
func under(v any, limit float64) any {
	const room = 0.9
	switch x := v.(type) {
	case float64:
		if limit > 0 && x >= limit*room {
			return math.Floor(math.Mod(x, limit*room)*100) / 100
		}
	case int:
		if limit > 0 && float64(x) >= limit {
			return x % max(int(limit), 1)
		}
	}
	return v
}

// shorten cuts s to limit bytes, which fits a limit in characters too, never in the middle of a letter.
func shorten(s string, limit int) string {
	if len(s) <= limit {
		return s
	}
	for limit > 0 && !utf8.RuneStart(s[limit]) {
		limit--
	}
	return s[:limit]
}

type valueFunc func(g *gen, c Column) any

// makers draw the value of each generator; a table keeps every generator small.
var makers = map[string]valueFunc{
	"email": func(g *gen, _ Column) any {
		return fmt.Sprintf("%s.%s%d@example.test", g.lang.ascii(g.lang.first(g.f)), g.lang.ascii(g.lang.last(g.f)),
			g.f.IntN(1000))
	},
	"first_name": func(g *gen, _ Column) any { return g.lang.first(g.f) },
	"last_name":  func(g *gen, _ Column) any { return g.lang.last(g.f) },
	"name":       func(g *gen, _ Column) any { return g.lang.first(g.f) + " " + g.lang.last(g.f) },
	"username": func(g *gen, _ Column) any {
		return fmt.Sprintf("%s%d", g.lang.ascii(g.lang.first(g.f)), g.f.IntN(10000))
	},
	"phone":    func(g *gen, _ Column) any { return fmt.Sprintf("+1555%07d", g.f.IntN(10000000)) },
	"amount":   func(g *gen, _ Column) any { return float64(g.f.IntN(500000)) / 100 },
	"quantity": func(g *gen, _ Column) any { return 1 + g.f.IntN(20) },
	"address": func(g *gen, _ Column) any {
		return fmt.Sprintf("%s %d", g.lang.street(g.f), 1+g.f.IntN(999))
	},
	"city":    func(g *gen, _ Column) any { return g.lang.city(g.f) },
	"country": func(g *gen, _ Column) any { return g.lang.country(g.f) },
	"zip":     func(g *gen, _ Column) any { return fmt.Sprintf("%05d", g.f.IntN(100000)) },
	"url": func(g *gen, _ Column) any {
		return fmt.Sprintf("https://%s.example.test/%s", g.lang.word(g.f), g.lang.word(g.f))
	},
	"slug":  func(g *gen, _ Column) any { return g.lang.word(g.f) + "-" + g.lang.word(g.f) },
	"title": func(g *gen, _ Column) any { return g.lang.sentence(g.f, 3+g.f.IntN(3)) },
	"paragraph": func(g *gen, _ Column) any {
		return g.lang.sentence(g.f, 12+g.f.IntN(10)) + "."
	},
	"company": func(g *gen, _ Column) any { return g.lang.last(g.f) + " " + g.lang.word(g.f) },
	"ip": func(g *gen, _ Column) any {
		return fmt.Sprintf("10.%d.%d.%d", g.f.IntN(256), g.f.IntN(256), 1+g.f.IntN(254))
	},
	"uuid": func(g *gen, c Column) any {
		if id := g.f.UUID(); c.Len != hexUUID {
			return id
		} else {
			return strings.ReplaceAll(id, "-", "")
		}
	},
	"date": func(g *gen, _ Column) any { return epoch.AddDate(0, 0, -g.f.IntN(720)).Format("2006-01-02") },
	"datetime": func(g *gen, _ Column) any {
		return epoch.Add(-time.Duration(g.f.IntN(720*24*60)) * time.Minute).Format("2006-01-02 15:04:05")
	},
	"bool":  flag,
	"int":   func(g *gen, c Column) any { return g.f.IntN(intMax(c)) },
	"float": func(g *gen, _ Column) any { return float64(g.f.IntN(100000)) / 100 },
	"json":  func(*gen, Column) any { return "{}" },
	"password_hash": func(*gen, Column) any {
		return "$2y$10$abcdefghijklmnopqrstuuABCDEFGHIJKLMNOPQRSTUVWXYZ01234"
	},
}

func (g *gen) byName(name string, c Column) any {
	if mk, ok := makers[name]; ok {
		return mk(g, c)
	}
	if mk, ok := typedMakers[name]; ok {
		return mk(g, c)
	}
	return g.lang.word(g.f)
}

func intMax(c Column) int {
	switch c.Type {
	case "tinyint", "smallint":
		return 100
	default:
		return 10000
	}
}
