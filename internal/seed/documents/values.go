package documents

import (
	"fmt"
	"math"
	"regexp"
	"strings"
	"time"
	"unicode"

	"github.com/camtordev/bunji/internal/seed/synth"
)

// Names whose value the rules of the tables do not cover, in snake_case.
var (
	// absentName are values that change how a document is treated (deleted, locked) or that another system issues; an
	// optional one stays out.
	absentName = regexp.MustCompile(`delet|remov|expir|archiv|banned|blocked|locked|cancel|token|secret|otp|reset|` +
		`stripe|api_?key|google|facebook|github|twitter|linkedin|(^|_)salt$`)
	// offName are flags that hide a document or give privileges.
	offName   = regexp.MustCompile(`delet|remov|expir|archiv|banned|blocked|locked|cancel|hidden|disabled|admin|draft`)
	roleName  = regexp.MustCompile(`(^|_)(role|admin|permission|type_of_user|user_type)s?$`)
	mimeName  = regexp.MustCompile(`mime|content_type|(image|file|photo|cover)_type`)
	imageName = regexp.MustCompile(`(^|_)(image|img|photo|picture|pic|avatar|thumbnail|cover|logo|banner|cdn)s?` +
		`(_(url|uri|path|src|link))?$`)
	colorName  = regexp.MustCompile(`(^|_)colou?r$`)
	codeName   = regexp.MustCompile(`(^|_)(code|sku|isbn|reference|serial)$`)
	statusName = regexp.MustCompile(`(^|_)(status|state)$`)
	moneyName  = regexp.MustCompile(`(^|_)currency$`)
	brandName  = regexp.MustCompile(`(^|_)(manufacturer|brand|publisher|supplier|vendor)$`)
	textName   = regexp.MustCompile(`(^|_)(text|message|summary|excerpt|review|details?|about|caption|answer)$`)
	birthName  = regexp.MustCompile(`birth|(^|_)dob$`)
	rateName   = regexp.MustCompile(`rating|stars|(^|_)(rate|score)$`)
	yearName   = regexp.MustCompile(`(^|_)year$`)
	percent    = regexp.MustCompile(`discount|percent`)
	pageName   = regexp.MustCompile(`(^|_)pages?(_|$)`)
	countName  = regexp.MustCompile(`qty|quantity|count|stock|units`)
	// personName are the fields, and the models, whose name is the one of a person.
	personName = regexp.MustCompile(`(^|_)(user|author|customer|person|people|member|employee|student|teacher|doctor|` +
		`patient|client|contact|owner|artist|actor|director|player|profile|instructor|seller|buyer|guest|driver)s?$`)
)

// textRules choose the generator of a text by the name of the field, before the rules of the tables.
var textRules = []struct {
	re  *regexp.Regexp
	gen string
}{{personName, "name"}, {brandName, "company"}, {textName, "paragraph"}}

// values draws the values of one model.
type values struct {
	*synth.Values
	model string
}

// leaves reports whether a field stays out of the document: the application gives it its default, or nothing at all is
// a better value.
func (v *values) leaves(f *field) bool {
	name := snake(f.Name)
	switch f.Kind {
	case kindBool:
		return f.Default != nil
	case kindString:
		return leavesText(f, name)
	case kindNumber:
		n, given := f.Default.(float64)
		return given && n != 0
	case kindDate:
		return !f.Required && absentName.MatchString(name)
	case kindObjectID:
		return f.Ref == "" && !f.Required && f.Name != idField
	case kindObject, kindArray, kindBuffer, kindUUID:
		return false
	}
	return !f.Required
}

// leavesText is leaves for a text. A list of options varies, except for the ones that give privileges.
func leavesText(f *field, name string) bool {
	text, given := f.Default.(string)
	given = given && text != ""
	if len(f.Enum) > 0 {
		return given && roleName.MatchString(name)
	}
	return given || !f.Required && absentName.MatchString(name)
}

// scalar makes the value of a field that is neither a list nor an object nor a reference.
func (v *values) scalar(f *field, row int) any {
	if len(f.Enum) > 0 {
		return f.Enum[v.IntN(len(f.Enum))]
	}
	name := snake(f.Name)
	switch f.Kind {
	case kindString:
		return v.text(f, name, row)
	case kindNumber:
		return v.number(f, name)
	case kindDate:
		return v.date(f, name)
	case kindBool:
		return !offName.MatchString(name) && v.IntN(4) > 0
	case kindObjectID:
		return v.Hex(24)
	case kindUUID:
		return v.Draw("uuid")
	case kindBuffer:
		return map[string]any{"$buffer": v.picture()}
	}
	return map[string]any{}
}

// identifier makes the _id of document row, or a reference that has nothing to point to.
func (v *values) identifier(f *field, row int) any {
	switch {
	case f == nil || f.Kind == kindObjectID:
		return v.Hex(24)
	case f.Kind == kindNumber:
		return row + 1
	}
	return v.Draw("uuid")
}

func (v *values) text(f *field, name string, row int) string {
	if f.Match != "" {
		if s, ok := v.matching(f, name, row); ok {
			return s
		}
	}
	return limit(v.named(f, name, row), f.MinLength, f.MaxLength)
}

// matching looks for a text that matches the pattern of the field: first the value of its name, then one made from the
// pattern. A pattern that only JavaScript understands gives none.
func (v *values) matching(f *field, name string, row int) (string, bool) {
	flags := ""
	if f.IgnoreCase {
		flags = "(?i)"
	}
	re, err := regexp.Compile(flags + f.Match)
	if err != nil {
		return "", false
	}
	if s := limit(v.named(f, name, row), f.MinLength, f.MaxLength); re.MatchString(s) {
		return s, true
	}
	for range maxAttempts {
		if s, ok := v.Matching(re); ok && fits(s, f) {
			return s, true
		}
	}
	return "", false
}

func fits(s string, f *field) bool {
	n := len([]rune(s))
	return n >= f.MinLength && (f.MaxLength == 0 || n <= f.MaxLength)
}

// named makes a text by the name of the field.
func (v *values) named(f *field, name string, row int) string {
	switch {
	case mimeName.MatchString(name):
		return "image/png"
	case imageName.MatchString(name):
		if s := "data:image/png;base64," + v.picture(); f.MaxLength == 0 || len(s) <= f.MaxLength {
			return s
		}
	case colorName.MatchString(name):
		return "#" + v.Hex(6)
	case codeName.MatchString(name):
		return fmt.Sprintf("%s-%04d", strings.ToUpper(v.Hex(3)), 1000+row)
	case statusName.MatchString(name):
		return "active"
	case moneyName.MatchString(name):
		return "USD"
	case name == "name" && !personName.MatchString(snake(v.model)):
		return v.title(2)
	}
	for _, r := range textRules {
		if r.re.MatchString(name) {
			return fmt.Sprint(v.Draw(r.gen))
		}
	}
	gen, known := synth.Recognize(name)
	if !known {
		return fmt.Sprint(v.Draw("word"))
	}
	if n, ok := v.Draw(gen).(float64); ok {
		return fmt.Sprintf("%.2f", n)
	}
	return fmt.Sprint(v.Draw(gen))
}

// title returns words that start with a capital, the name of a thing.
func (v *values) title(words int) string {
	out := make([]string, words)
	for i := range out {
		out[i] = capital(fmt.Sprint(v.Draw("word")))
	}
	return strings.Join(out, " ")
}

func capital(s string) string {
	r := []rune(s)
	if len(r) > 0 {
		r[0] = unicode.ToUpper(r[0])
	}
	return string(r)
}

func (v *values) number(f *field, name string) any {
	gen, _ := synth.Recognize(name)
	n := float64(1 + v.IntN(100))
	switch {
	case rateName.MatchString(name):
		n = float64(1 + v.IntN(5))
	case yearName.MatchString(name):
		n = float64(1980 + v.IntN(45))
	case percent.MatchString(name):
		n = float64(5 * v.IntN(11))
	case pageName.MatchString(name):
		n = float64(80 + v.IntN(500))
	case gen == "quantity" || countName.MatchString(name):
		n = float64(1 + v.IntN(20))
	case gen == "amount":
		n = float64(100+v.IntN(50000)) / 100
	case gen == "phone":
		n = 5550000000 + float64(v.IntN(10000000))
	}
	return within(v, n, f.Min, f.Max)
}

// within moves n between the limits of the field when it is outside.
func within(v *values, n float64, low, high *float64) float64 {
	switch {
	case low != nil && high != nil && (n < *low || n > *high):
		return *low + float64(v.IntN(int(math.Min(*high-*low, math.MaxInt32))+1))
	case low != nil && n < *low:
		return *low + n
	case high != nil && n > *high:
		return *high - float64(v.IntN(int(math.Min(math.Abs(*high), 10))+1))
	}
	return n
}

// date draws a date around the fixed point of the tables; the one of a birth is of an adult.
func (v *values) date(f *field, name string) any {
	at, err := time.Parse(time.DateTime, fmt.Sprint(v.Draw("datetime")))
	if err != nil {
		return nil
	}
	if birthName.MatchString(name) {
		at = at.AddDate(-18-v.IntN(45), 0, 0)
	}
	ms := float64(at.UnixMilli())
	day := float64(24 * time.Hour / time.Millisecond)
	switch {
	case f.Min != nil && ms < *f.Min:
		ms = *f.Min + day*float64(v.IntN(30))
	case f.Max != nil && ms > *f.Max:
		ms = *f.Max - day*float64(v.IntN(30))
	}
	if f.Min != nil && f.Max != nil && (ms < *f.Min || ms > *f.Max) {
		ms = *f.Min
	}
	return time.UnixMilli(int64(ms)).UTC().Format(time.RFC3339)
}

// coordinates returns a longitude and a latitude.
func (v *values) coordinates() []any {
	return []any{float64(v.IntN(18000))/100 - 90, float64(v.IntN(10000))/100 - 50}
}

// distinct changes a value so that no other document has it.
func distinct(v any, row int) any {
	switch x := v.(type) {
	case string:
		if at := strings.IndexByte(x, '@'); at > 0 {
			return fmt.Sprintf("%s%d%s", x[:at], row+1, x[at:])
		}
		return fmt.Sprintf("%s-%d", x, row+1)
	case float64:
		return x + float64(row+1)*1000
	}
	return v
}

// limit fits a text in the lengths of the field.
func limit(s string, low, high int) string {
	r := []rune(s)
	for len(r) < low {
		r = append(r, []rune(" "+s)...)
	}
	if high > 0 && len(r) > high {
		r = r[:high]
	}
	if cut := strings.TrimSpace(string(r)); len([]rune(cut)) >= low {
		return cut
	}
	return string(r)
}

// slug returns the text as a part of an address.
func slug(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		switch {
		case r >= 'a' && r <= 'z' || r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == ' ' || r == '-':
			b.WriteByte('-')
		case strings.ContainsRune("áéíóúñ", r):
			b.WriteString(map[rune]string{'á': "a", 'é': "e", 'í': "i", 'ó': "o", 'ú': "u", 'ñ': "n"}[r])
		}
	}
	return strings.Trim(b.String(), "-")
}

// snake writes a name of JavaScript the way the rules read it: coverImageType is cover_image_type.
func snake(name string) string {
	var b strings.Builder
	prev := '_'
	for _, r := range name {
		if unicode.IsUpper(r) && !unicode.IsUpper(prev) && prev != '_' {
			b.WriteByte('_')
		}
		b.WriteRune(unicode.ToLower(r))
		prev = r
	}
	return b.String()
}
