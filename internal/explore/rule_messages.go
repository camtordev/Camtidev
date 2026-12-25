package explore

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/camtordev/bunji/internal/model"
)

// The error messages of forms, in English and Spanish, that say by themselves which rule failed.
var (
	rangeMessage = regexp.MustCompile(`(?i)\b(?:between|entre)\s+(\d+)\s+(?:and|y|e|to|a)\s+(\d+)\s+(?:char|car[aá]c)`)
	// spanMessage is a range written with a sign, in any language: "须在2～8个字符之间", "3-20 Zeichen".
	spanMessage = regexp.MustCompile(`(?:^|\D)(\d{1,5})\s*(?:-|~|～|–|—|至|到|\.\.)\s*(\d{1,5})(?:\D|$)`)
	maxMessage  = regexp.MustCompile(`(?i)(?:\b(?:at most|no more than|(?:greater|longer|more) than|` +
		`maximum(?: is| of)?|exceed|superar|m[aá]s de|mayor (?:a|que)|m[aá]ximo(?: es| de)?|` +
		`como m[aá]ximo))\s+(?:los\s+)?(\d+)\s+(?:char|car[aá]c)`)
	minMessage = regexp.MustCompile(`(?i)(?:\b(?:at least|(?:fewer|less|shorter) than|minimum(?: is| of)?|al menos|` +
		`menos de|menor (?:a|que)|m[ií]nimo(?: es| de)?|como m[ií]nimo))\s+(\d+)\s+(?:char|car[aá]c)`)
	uniqueMessage = regexp.MustCompile(`(?i)\balready\b.*\b(?:use|used|taken|exists?|registered)\b|` +
		`\bya\b.*\b(?:uso|existe|registrad[oa]|tomad[oa]|utilizad[oa])\b`)
	urlMessage   = regexp.MustCompile(`(?i)\b(?:invalid|valid)\s+url\b|\burl\b.*\b(?:invalid|inv[aá]lida|v[aá]lida)\b`)
	emailMessage = regexp.MustCompile(`(?i)\b(?:invalid|valid)\s+e-?mail\b|\be-?mail\b.*\binvalid\b|` +
		`\bcorreo\b.*\b(?:inv[aá]lido|v[aá]lid[oa])(?:\W|$)`)
	// existsMessage is about an account that is not there, as when a password is recovered.
	existsMessage = regexp.MustCompile(`(?i)(?:can't|cannot|can not|could not|couldn't|unable to) find\b.*` +
		`\b(?:user|account)\b|\bno (?:user|account)\b.*\b(?:found|exists?|registered)\b|` +
		`\bno (?:existe|encontramos|se encontr[oó])\b.*\b(?:usuario|cuenta)\b|` +
		`\b(?:user|account|usuario|cuenta)\b.*(?:not found|(?:does not|doesn't) exist|no existe|` +
		`no encontrad[oa])`)
	// matchMessage is about two values that must be the same.
	matchMessage = regexp.MustCompile(`(?i)(?:does not|doesn't|do not|don't|didn't|must|should|not)\s+(?:be\s+)?` +
		`(?:match|equal|the same)|\bno coinciden?\b|\bdeben? (?:coincidir|ser iguales)\b`)
	// errorCue is a text that complains about a value, not one that only shows it.
	errorCue = regexp.MustCompile(`(?i)can't|cannot|can not|\bmust\b|invalid|is too|required|already|should|doesn't|` +
		`does not|is not|obligatori|\bdebe\b|no puede|inv[aá]lid|no es v[aá]lid|\bya\b|demasiado|requerid`)
)

// A comparison means one thing in a complaint and the opposite in a demand: "it has less than 8 characters" and "it
// can't be less than 8" are about a minimum, and "it must be less than 200" is a maximum.
var (
	comparison = regexp.MustCompile(`(?i)\bthan\b|\b(?:m[aá]s|menos) de\b|\bm(?:ay|en)or\b`)
	demand     = regexp.MustCompile(`(?i)\b(?:must|should|shall|ha(?:s|ve) to|needs? to|debe[n]?|tienen? que|` +
		`deber[ií]an?)\b|\bplease\b|\bpor favor\b`)
	denial = regexp.MustCompile(`(?i)\b(?:not|no|never|cannot|nunca)\b|n['’]t\b`)
)

// attributeRules returns the rules that the page itself declares in the attributes of a control.
func attributeRules(e Element) []ruleProbe {
	var out []ruleProbe
	if e.MaxLength > 0 {
		out = append(out, ruleProbe{kind: model.RuleMaxLength, param: strconv.Itoa(e.MaxLength)})
	}
	if e.MinLength > 0 {
		out = append(out, ruleProbe{kind: model.RuleMinLength, param: strconv.Itoa(e.MinLength)})
	}
	for kind, v := range map[model.RuleKind]string{model.RulePattern: e.Pattern, model.RuleMin: e.Min,
		model.RuleMax: e.Max} {
		if v != "" {
			out = append(out, ruleProbe{kind: kind, param: v})
		}
	}
	if closedSet(e.Values) && !listsRecords(e) {
		out = append(out, ruleProbe{kind: model.RuleEnum, param: strings.Join(e.Values, ",")})
	}
	if e.Accept != "" && !slices.Contains([]string{"*", "*/*"}, e.Accept) {
		out = append(out, ruleProbe{kind: model.RuleCustom, param: "accept:" + strings.ReplaceAll(e.Accept, " ", "")})
	}
	slices.SortFunc(out, func(a, b ruleProbe) int { return strings.Compare(string(a.kind), string(b.kind)) })
	return out
}

// optionCode matches a value that the code of the system chose, as "low" or "ROLE_ADMIN". A number or a text with
// spaces may be the key or the name of a record, and the list of the records changes.
var optionCode = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9]*(?:[._-][A-Za-z0-9]+)*$`)

// closedSet reports whether the options of a control are a closed set of codes. Two that send the same have no value of
// their own: the browser sends "on" for each.
func closedSet(values []string) bool {
	return len(values) > 1 && len(slices.Compact(slices.Sorted(slices.Values(values)))) == len(values) &&
		!slices.ContainsFunc(values, func(v string) bool { return !optionCode.MatchString(v) || recordKeyValue(v) })
}

var (
	// languageCode matches the code of a country, a language or a currency.
	languageCode = regexp.MustCompile(`^(?:[A-Z]{2,3}|[a-z]{2,3})(?:[-_][A-Za-z]{2})?$`)
	// properWord matches a word that may be the name of a person, a city or a category.
	properWord = regexp.MustCompile(`^[A-Z][a-z]+$`)
	// property matches the fields that choose a quality of the record, whose values the code knows.
	property = regexp.MustCompile(`(?i)status|state|estado|gender|sex|g[eé]nero|type|tipo|role?$|level|nivel|priorit|` +
		`prioridad|severity|size|payment|pago|shift|turno|condition|visib|unit|unidad`)
)

// manyCodes is from how many codes on a list is one of the countries or languages, which are data.
const manyCodes = 8

// listsRecords reports whether the options of a control are likely what the system keeps, and not what its code
// accepts: a filter may list anything that there is to see, and a list of plain names may be one of people. Nobody
// writes one radio button for each record.
func listsRecords(e Element) bool {
	all := func(re *regexp.Regexp) bool {
		return !slices.ContainsFunc(e.Values, func(v string) bool { return !re.MatchString(v) })
	}
	return strings.HasPrefix(e.Sends, "GET ") && !property.MatchString(e.Field) ||
		len(e.Values) >= manyCodes && all(languageCode) ||
		e.Tag == "select" && slices.Equal(e.Values, e.Options) && all(properWord) && !property.MatchString(e.Field)
}

// recordCode matches the keys that a database makes: long hexadecimal ones, and the codes with a number of three digits
// or more, as INV-0001.
var recordCode = regexp.MustCompile(`^[0-9a-fA-F-]{16,}$|(?:^|[A-Z]|[-_.])\d{3,}$`)

// randomPart is the length from which letters and digits together are a key that a library made: a CUID or a nanoid.
const randomPart = 9

// recordKeyValue reports whether an option sends the key of a record.
func recordKeyValue(v string) bool {
	if recordCode.MatchString(v) {
		return true
	}
	return slices.ContainsFunc(strings.FieldsFunc(v, func(r rune) bool { return strings.ContainsRune("._-", r) }),
		func(part string) bool { return len(part) >= randomPart && digitInside.MatchString(part) })
}

// digitInside matches a digit between letters.
var digitInside = regexp.MustCompile(`[A-Za-z]\d+[A-Za-z]`)

// rulesIn returns the rules an error message names, with their limits: "between 1 and 60 characters" is a minimum and
// a maximum length. A message that names none gives nothing.
func rulesIn(text string) []ruleProbe {
	if m := rangeMessage.FindStringSubmatch(text); m != nil {
		return []ruleProbe{{kind: model.RuleMaxLength, param: m[2]}, {kind: model.RuleMinLength, param: m[1]}}
	}
	for _, limit := range []struct {
		re             *regexp.Regexp
		kind, demanded model.RuleKind
	}{{maxMessage, model.RuleMaxLength, model.RuleMinLength}, {minMessage, model.RuleMinLength, model.RuleMaxLength}} {
		if m := limit.re.FindStringSubmatchIndex(text); m != nil {
			kind, compares := limit.kind, comparison.MatchString(text[m[0]:m[1]])
			if compares && demand.MatchString(text[:m[0]]) && !denial.MatchString(text[:m[1]]) {
				kind = limit.demanded
			}
			return []ruleProbe{{kind: kind, param: text[m[2]:m[3]]}}
		}
	}
	switch {
	case uniqueMessage.MatchString(text):
		return []ruleProbe{{kind: model.RuleUnique}}
	case urlMessage.MatchString(text):
		return []ruleProbe{{kind: model.RuleCustom, param: "url"}}
	case emailMessage.MatchString(text):
		return []ruleProbe{{kind: model.RuleEmail}}
	case existsMessage.MatchString(text):
		return []ruleProbe{{kind: model.RuleExists}}
	}
	return nil
}

// tokenMessage is about the link or the code that opened a form, not about what was written in it: "This password reset
// token is invalid" (super-blog).
var tokenMessage = regexp.MustCompile(`(?i)\b(?:token|link|code|enlace|c[oó]digo)\b.*\b(?:invalid|expired|` +
	`inv[aá]lid[oa]|no v[aá]lido|caducad[oa]|expirad[oa])\b`)

// provenRules are the rules that a message proves: the ones it names and the one the probe put to the test. A
// message that names a rule is about that one: "Invalid URL." after an overlong value is no length limit.
func provenRules(text string, tested ruleProbe, wasTested bool) []ruleProbe {
	named := rulesIn(text)
	if !wasTested {
		return named
	}
	if tested.kind == model.RuleMaxLength && tested.param == "" {
		if len(named) > 0 {
			return named
		}
		if m := spanMessage.FindStringSubmatch(text); m != nil && less(m[1], m[2]) {
			return []ruleProbe{{kind: model.RuleMaxLength, param: m[2]}, {kind: model.RuleMinLength, param: m[1]}}
		}
		limit, ok := lengthLimitIn(text)
		if !ok {
			return nil
		}
		return []ruleProbe{{kind: model.RuleMaxLength, param: limit}}
	}
	if tested.kind == model.RuleUnique && (tokenMessage.MatchString(text) || len(named) > 0 &&
		!slices.ContainsFunc(named, func(n ruleProbe) bool { return n.kind == model.RuleUnique })) {
		return named // the address that another user has was refused for something else
	}
	out := []ruleProbe{tested}
	for _, n := range named {
		if n.kind != tested.kind {
			out = append(out, n)
		}
	}
	return out
}

// fieldLead matches what a message says before the name of its field: "The name field is required", "El campo nombre es
// obligatorio", "El valor del campo correo ya está en uso".
var fieldLead = regexp.MustCompile(`^(?:the |(?:el |la )?(?:valor del )?campo |el |la )`)

func less(a, b string) bool {
	x, errX := strconv.Atoi(a)
	y, errY := strconv.Atoi(b)
	return errX == nil && errY == nil && x < y
}

// listedMessage returns the error of the list above or below a form, as Rails ("Email has already been taken") and
// Laravel ("The email field is required") show it, that starts with the name of the field e; "" when there is none.
func listedMessage(e Element, texts []string) string {
	field := e.Field
	if i := strings.LastIndex(strings.TrimSuffix(field, "]"), "["); i >= 0 {
		field = strings.TrimSuffix(field[i+1:], "]") // user[first_name]
	}
	names := []string{strings.ToLower(strings.TrimSpace(strings.TrimRight(e.Name, " :*"))),
		strings.ToLower(strings.NewReplacer("_", " ", "-", " ").Replace(field))}
	for _, t := range texts {
		low := strings.ToLower(strings.TrimSpace(t))
		if len(low) > 200 || !errorCue.MatchString(low) {
			continue
		}
		named := fieldLead.ReplaceAllString(low, "")
		for _, n := range names {
			if n != "" && (strings.HasPrefix(low, n+" ") || strings.HasPrefix(named, n+" ")) {
				return strings.TrimSpace(t)
			}
		}
	}
	return ""
}
